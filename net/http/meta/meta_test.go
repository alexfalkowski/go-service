package meta_test

import (
	"net/http/httptest"
	"testing"
	"unicode/utf8"

	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/http"
	httpmeta "github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"github.com/stretchr/testify/require"
)

func TestWithRequestResponseStoresPairedValues(t *testing.T) {
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/test", http.NoBody)
	require.NoError(t, err)
	res := httptest.NewRecorder()

	ctx := httpmeta.WithRequestResponse(t.Context(), req, res)

	require.Same(t, req, httpmeta.Request(ctx))
	require.Same(t, res, httpmeta.Response(ctx))
}

func TestRequestResponseReturnsNilWithoutMetadata(t *testing.T) {
	require.Nil(t, httpmeta.Request(t.Context()))
	require.Nil(t, httpmeta.Response(t.Context()))
}

func TestWithRouteMissStoresMuxResult(t *testing.T) {
	require.False(t, httpmeta.IsRouteMiss(t.Context()), "before routing")

	ctx := httpmeta.WithRouteMiss(t.Context(), true)
	require.True(t, httpmeta.IsRouteMiss(ctx), "route miss")
	require.False(t, httpmeta.IsRouteMiss(httpmeta.WithRouteMiss(ctx, false)), "subsequent match")
}

func TestLimiterReturnsNilWithoutWithLimiter(t *testing.T) {
	require.Nil(t, httpmeta.Limiter(t.Context()))
}

func TestWithLimiterAllowsNil(t *testing.T) {
	ctx := httpmeta.WithLimiter(t.Context(), nil)

	require.Nil(t, httpmeta.Limiter(ctx))
}

func TestWithLimiterStoresLimiter(t *testing.T) {
	lim := &test.AllowAllLimiter{}

	ctx := httpmeta.WithLimiter(t.Context(), lim)

	require.Same(t, lim, httpmeta.Limiter(ctx))
}

func TestRoundTripperAppendDoesNotOverwriteRequestID(t *testing.T) {
	roundTripper := httpmeta.NewRoundTripper(
		env.UserAgent("agent"),
		test.StaticIDGenerator("request-id"),
		test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			req.Header.Add(http.UserAgentKey, "next-agent")

			require.Equal(t, []string{"agent", "next-agent"}, req.Header.Values(http.UserAgentKey))
			require.Equal(t, []string{"request-id"}, req.Header.Values(http.RequestIDKey))

			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody}, nil
		}),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := roundTripper.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Empty(t, req.Header.Values(http.UserAgentKey))
	require.Empty(t, req.Header.Values(http.RequestIDKey))
}

func TestRoundTripperSanitizesInvalidMetadata(t *testing.T) {
	roundTripper := httpmeta.NewRoundTripper(
		env.UserAgent("fallback-agent"),
		test.StaticIDGenerator("generated-id"),
		test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			require.Equal(t, "fallback-agent", req.Header.Get(http.UserAgentKey))
			require.Equal(t, "generated-id", req.Header.Get(http.RequestIDKey))
			require.Equal(t, "aa\x01bb", meta.UserAgent(req.Context()).Value())
			require.Equal(t, "aa\x01bb", meta.RequestID(req.Context()).Value())

			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody}, nil
		}),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)
	req.Header.Set(http.UserAgentKey, "aa\x01bb")
	req.Header.Set(http.RequestIDKey, "aa\x01bb")

	res, err := roundTripper.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
}

func TestRoundTripperOmitsInvalidUserAgentFallback(t *testing.T) {
	roundTripper := httpmeta.NewRoundTripper(
		env.UserAgent("fallback-\x01agent"),
		test.StaticIDGenerator("generated-id"),
		test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			require.Equal(t, []string{strings.Empty}, req.Header.Values(http.UserAgentKey))

			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody}, nil
		}),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)
	req.Header.Set(http.UserAgentKey, "aa\x01bb")

	res, err := roundTripper.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
}

func TestRoundTripperOmitsInvalidUserAgentFallbackOnWire(t *testing.T) {
	userAgent := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		userAgent <- req.Header.Get(http.UserAgentKey)
		res.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	roundTripper := httpmeta.NewRoundTripper(env.UserAgent("fallback-\x01agent"), test.StaticIDGenerator("generated-id"), http.DefaultTransport)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, http.NoBody)
	require.NoError(t, err)

	res, err := roundTripper.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Empty(t, <-userAgent)
}

func TestRoundTripperKeepsHighByteMetadata(t *testing.T) {
	roundTripper := httpmeta.NewRoundTripper(
		env.UserAgent("fallback-agent"),
		test.StaticIDGenerator("generated-id"),
		test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			require.Equal(t, "aaé", req.Header.Get(http.UserAgentKey))
			require.Equal(t, "aaé", req.Header.Get(http.RequestIDKey))

			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody}, nil
		}),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)
	req.Header.Set(http.UserAgentKey, "aaé")
	req.Header.Set(http.RequestIDKey, "aaé")

	res, err := roundTripper.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
}

func TestRoundTripperHandlesNilRequestHeader(t *testing.T) {
	roundTripper := httpmeta.NewRoundTripper(
		env.UserAgent("agent"),
		test.StaticIDGenerator("request-id"),
		test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			require.Equal(t, "agent", req.Header.Get(http.UserAgentKey))
			require.Equal(t, "request-id", req.Header.Get(http.RequestIDKey))

			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody}, nil
		}),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)
	req.Header = nil

	res, err := roundTripper.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Nil(t, req.Header)
}

func TestRoundTripperStoresServiceMethod(t *testing.T) {
	roundTripper := httpmeta.NewRoundTripper(
		env.UserAgent("agent"),
		test.StaticIDGenerator("request-id"),
		test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			require.Equal(t, meta.Ignored("http"), meta.Transport(req.Context()))
			require.Equal(t, meta.Ignored("/users/123"), meta.ServiceMethod(req.Context()))
			require.NotContains(t, meta.Strings(req.Context()), meta.ServiceMethodKey)

			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody}, nil
		}),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com/users/123", http.NoBody)
	require.NoError(t, err)

	res, err := roundTripper.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
}

func TestHandlerAppendDoesNotOverwriteRequestID(t *testing.T) {
	handler := httpmeta.NewHandler(env.UserAgent("agent"), env.Version("v1"), test.StaticIDGenerator("request-id"), nil, 1024)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/test", http.NoBody)
	require.NoError(t, err)
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req, func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Add(http.ServiceVersionKey, "v2")

		require.Equal(t, []string{"1", "v2"}, res.Header().Values(http.ServiceVersionKey))
		require.Equal(t, []string{"request-id"}, res.Header().Values(http.RequestIDKey))
	})
}

func TestHandlerStampsSpanWithMeta(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)

	handler := httpmeta.NewHandler(env.UserAgent("agent"), env.Version("v1"), test.StaticIDGenerator("request-id"), nil, 1024)
	ctx, span := tracer.GetProvider().Tracer(test.Name.String()).Start(t.Context(), "request")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "/users/123", http.NoBody)
	require.NoError(t, err)
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req, func(http.ResponseWriter, *http.Request) {})
	span.End()

	spans := exporter.Spans()
	require.Len(t, spans, 1)

	values := make(map[string]string)
	for _, attr := range spans[0].Attributes() {
		values[string(attr.Key)] = attr.Value.AsString()
	}
	require.Equal(t, "request-id", values[meta.RequestIDKey])
}

func TestHandlerBoundsSpanMetaWithoutChangingRequestID(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)
	requestID := "aaé"

	handler := httpmeta.NewHandler(env.UserAgent("agent"), env.Version("v1"), test.StaticIDGenerator("generated-id"), nil, 3)
	ctx, span := tracer.GetProvider().Tracer(test.Name.String()).Start(t.Context(), "request")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "/users/123", http.NoBody)
	require.NoError(t, err)
	req.Header.Set(http.RequestIDKey, requestID)
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req, func(_ http.ResponseWriter, req *http.Request) {
		require.Equal(t, requestID, meta.RequestID(req.Context()).Value())
	})
	span.End()

	spans := exporter.Spans()
	require.Len(t, spans, 1)

	values := make(map[string]string)
	for _, attr := range spans[0].Attributes() {
		values[string(attr.Key)] = attr.Value.AsString()
	}
	require.Equal(t, "aa", values[meta.RequestIDKey])
	require.True(t, utf8.ValidString(values[meta.RequestIDKey]))
	require.Equal(t, requestID, res.Header().Get(http.RequestIDKey))
}

func TestHandlerStoresServiceMethodFromPath(t *testing.T) {
	handler := httpmeta.NewHandler(env.UserAgent("agent"), env.Version("v1"), test.StaticIDGenerator("request-id"), nil, 1024)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/users/123", http.NoBody)
	require.NoError(t, err)
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req, func(_ http.ResponseWriter, req *http.Request) {
		require.Equal(t, meta.Ignored("http"), meta.Transport(req.Context()))
		require.Equal(t, meta.Ignored("/users/123"), meta.ServiceMethod(req.Context()))
		require.NotContains(t, meta.Strings(req.Context()), meta.ServiceMethodKey)
	})
}

func TestHandlerStoresServiceMethodFromPattern(t *testing.T) {
	mux := http.NewServeMux()
	router := http.NewRouter(mux, http.NewRoutePolicy())
	router.HandleRoute("GET /users/{id}", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	tests := []struct {
		mux     *http.ServeMux
		name    string
		method  string
		path    string
		pattern string
		service string
		status  int
	}{
		{mux, "matched route", http.MethodGet, "/users/123", "GET /users/{id}", "GET /users/{id}", http.StatusOK},
		{mux, "unknown path", http.MethodGet, "/users/123/posts", strings.Empty, "/users/123/posts", http.StatusNotFound},
		{mux, "wrong method", http.MethodPost, "/users/123", strings.Empty, "/users/123", http.StatusMethodNotAllowed},
		{nil, "no mux supplied", http.MethodGet, "/users/123", "/users/", "/users/", http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := httpmeta.NewHandler(env.UserAgent("agent"), env.Version("v1"), test.StaticIDGenerator("request-id"), tt.mux, 1024)
			chain := http.NewChainedHandlers(handler, test.RequestMiddleware(func(req *http.Request) {
				require.Equal(t, meta.Ignored("http"), meta.Transport(req.Context()))
				require.Equal(t, meta.Ignored(tt.service), meta.ServiceMethod(req.Context()))
				require.Equal(t, tt.pattern, req.Pattern)
				require.Equal(t, strings.IsEmpty(tt.pattern), httpmeta.IsRouteMiss(req.Context()))
				require.NotContains(t, meta.Strings(req.Context()), meta.ServiceMethodKey)
			}))
			chain.UseHandler(mux)
			outer := http.NewServeMux()
			outer.Handle("/users/", chain)
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, http.NoBody)
			res := httptest.NewRecorder()

			outer.ServeHTTP(res, req)

			require.Equal(t, tt.status, res.Code)
		})
	}
}

func TestHandlerTrimsForwardedIPAddr(t *testing.T) {
	handler := httpmeta.NewHandler(env.UserAgent("agent"), env.Version("v1"), test.StaticIDGenerator("request-id"), nil, 1024)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/test", http.NoBody)
	require.NoError(t, err)
	req.Header.Set(http.XForwardedForKey, " 203.0.113.7 , 70.41.3.18")
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req, func(_ http.ResponseWriter, req *http.Request) {
		require.Equal(t, meta.String("x-forwarded-for"), meta.Attribute(req.Context(), meta.IPAddrKindKey))
		require.Equal(t, meta.String("203.0.113.7"), meta.IPAddr(req.Context()))
	})
}

func TestHandlerStoresGeolocationAsIgnored(t *testing.T) {
	handler := httpmeta.NewHandler(env.UserAgent("agent"), env.Version("v1"), test.StaticIDGenerator("request-id"), nil, 1024)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/test", http.NoBody)
	require.NoError(t, err)
	req.Header.Set(http.GeolocationKey, "geo:47,11")
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req, func(_ http.ResponseWriter, req *http.Request) {
		geolocation := meta.Geolocation(req.Context())

		require.Equal(t, "geo:47,11", geolocation.Value())
		require.Empty(t, geolocation.String())
		require.NotContains(t, meta.Strings(req.Context()), meta.GeolocationKey)
	})
}
