package logger_test

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/content/stream"
	httpmeta "github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/rest"
	"github.com/alexfalkowski/go-service/v3/net/http/rpc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/runtime"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	httplogger "github.com/alexfalkowski/go-service/v3/transport/http/telemetry/logger"
	"github.com/stretchr/testify/require"
)

func TestHandlerLogsResponse(t *testing.T) {
	tests := []struct {
		name  string
		level string
		code  int
	}{
		{name: "success", code: http.StatusOK, level: "INFO"},
		{name: "client error", code: http.StatusBadRequest, level: "WARN"},
		{name: "server error", code: http.StatusInternalServerError, level: "ERROR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log, logs := test.NewBufferedJSONLogger()
			handler := httplogger.NewHandler(http.NewRoutePolicy(), log)
			res := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/greeter/say-hello", http.NoBody)

			handler.ServeHTTP(res, req, func(res http.ResponseWriter, _ *http.Request) {
				res.WriteHeader(tt.code)
			})

			require.Contains(t, logs.String(), `"level":"`+tt.level+`"`)
			require.Contains(t, logs.String(), `"msg":"http: get /greeter/say-hello"`)
			require.Contains(t, logs.String(), `"system":"http"`)
			require.Contains(t, logs.String(), `"http.request.method":"get"`)
			require.Contains(t, logs.String(), `"url.path":"/greeter/say-hello"`)
			require.NotContains(t, logs.String(), `"http.route":`)
			require.Contains(t, logs.String(), `"code":`+strconv.Itoa(tt.code))

			logs.Reset()
			ctx := test.WithUnsampledRemoteParent(t.Context())
			handler.ServeHTTP(httptest.NewRecorder(), req.WithContext(ctx), func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.code)
			})
			if tt.code == http.StatusOK {
				require.Empty(t, logs.String())
			} else {
				require.Contains(t, logs.String(), `"level":"`+tt.level+`"`)
			}
		})
	}
}

func TestHandlerLogsMatchedRoute(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	mux, policy := http.NewServeMux(), http.NewRoutePolicy()
	router := http.NewRouter(mux, policy)
	router.HandleRoute("GET example.com/repos/{owner}/{repo}", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusNoContent)
	}))
	metadata := httpmeta.NewHandler(test.UserAgent, test.Version, test.StaticIDGenerator("request-id"), mux, 1024)
	chain := http.NewChainedHandlers(metadata, httplogger.NewHandler(policy, log))
	chain.UseHandler(mux)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodHead, "https://example.com/repos/alexfalkowski/abgleich?token=secret", http.NoBody)
	res := httptest.NewRecorder()
	chain.ServeHTTP(res, req)

	require.Equal(t, http.StatusNoContent, res.Code)
	require.Contains(t, logs.String(), `"msg":"http: head /repos/{owner}/{repo}"`)
	require.Contains(t, logs.String(), `"http.request.method":"head"`)
	require.Contains(t, logs.String(), `"http.route":"/repos/{owner}/{repo}"`)
	require.Contains(t, logs.String(), `"url.path":"/repos/alexfalkowski/abgleich"`)
	require.NotContains(t, logs.String(), "token=secret")
}

func TestHandlerLogsRPCOnlyForRegisteredRPCRoutes(t *testing.T) {
	const path = "/greet.v1.Greeter/SayHello"
	tests := []struct {
		name    string
		message string
		rpc     bool
	}{
		{name: "ordinary POST", message: strings.Concat("http: post ", path)},
		{name: "RPC POST", message: "http: greet.v1.Greeter/SayHello", rpc: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log, logs := test.NewBufferedJSONLogger()
			mux, policy := http.NewServeMux(), http.NewRoutePolicy()
			router := http.NewRouter(mux, policy)
			if tt.rpc {
				server := rpc.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})
				server.Route(path, test.NoContent)
			} else {
				router.HandleRoute(strings.Concat("POST ", path), http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
					res.WriteHeader(http.StatusNoContent)
				}))
			}
			metadata := httpmeta.NewHandler(test.UserAgent, test.Version, test.StaticIDGenerator("request-id"), mux, 1024)
			chain := http.NewChainedHandlers(metadata, httplogger.NewHandler(policy, log))
			chain.UseHandler(mux)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewBufferString(`{}`))
			res := httptest.NewRecorder()
			chain.ServeHTTP(res, req)

			require.Less(t, res.Code, 400)
			require.Contains(t, logs.String(), strings.Concat(`"msg":"`, tt.message, `"`))
			require.Contains(t, logs.String(), `"http.request.method":"post"`)
			if tt.rpc {
				require.Contains(t, logs.String(), `"service":"greet.v1.Greeter"`)
				require.Contains(t, logs.String(), `"method":"SayHello"`)
			} else {
				require.NotContains(t, logs.String(), `"service":`)
				require.NotContains(t, logs.String(), `"method":`)
			}
		})
	}
}

func TestHandlerLogsStatusError(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	handler := httplogger.NewHandler(http.NewRoutePolicy(), log)
	res := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/greeter/say-hello", http.NoBody)

	handler.ServeHTTP(res, req, func(res http.ResponseWriter, req *http.Request) {
		require.NoError(t, status.WriteError(req.Context(), res, status.BadRequestError(test.ErrInvalid)))
	})

	require.Equal(t, http.StatusBadRequest, res.Code)
	test.RequireTrimmedResponseBody(t, res, "http: bad request")
	require.Contains(t, logs.String(), `"level":"WARN"`)
	require.Contains(t, logs.String(), `"error":"`+test.ErrInvalid.Error()+`"`)
}

func TestHandlerOmitsIgnoredAuthorization(t *testing.T) {
	const token = "secret-token"
	log, logs := test.NewBufferedJSONLogger()
	handler := httplogger.NewHandler(http.NewRoutePolicy(), log)
	ctx := meta.WithAttributes(t.Context(),
		meta.WithRequestID(meta.String("request-id")),
		meta.WithAuthorization(meta.Ignored(token)),
	)
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/greeter/say-hello", http.NoBody)

	handler.ServeHTTP(httptest.NewRecorder(), req, func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusUnauthorized)
	})

	require.Contains(t, logs.String(), `"request_id":"request-id"`)
	require.NotContains(t, logs.String(), `"authorization"`)
	require.NotContains(t, logs.String(), token)
}

func TestHandlerSkipsOperationPath(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	policy := http.NewRoutePolicy()
	http.NewRouter(http.NewServeMux(), policy).HandleRoute("GET /test/metrics", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), http.WithRouteOperation())
	handler := httplogger.NewHandler(policy, log)
	res := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test/metrics", http.NoBody)
	called := false

	handler.ServeHTTP(res, req, func(res http.ResponseWriter, _ *http.Request) {
		called = true
		res.WriteHeader(http.StatusNoContent)
	})

	require.True(t, called)
	require.Empty(t, logs.String())
}

func TestHandlerSkipsExcludedRequest(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	handler := httplogger.NewHandler(http.NewRoutePolicy(), log)
	ctx := telemetry.WithRequestExcluded(t.Context())
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/hello", http.NoBody)
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req, func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusNoContent)
	})

	require.Equal(t, http.StatusNoContent, res.Code)
	require.Empty(t, logs.String())
}

func TestHandlerSkipsOperationPanicLog(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	operation := http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		status.RecordError(req.Context(), runtime.ConvertRecover("boom"))
		res.WriteHeader(http.StatusInternalServerError)
	})
	policy := http.NewRoutePolicy()
	http.NewRouter(http.NewServeMux(), policy).HandleRoute("GET /test/metrics", operation, http.WithRouteOperation())
	handler := httplogger.NewHandler(policy, log)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test/metrics", http.NoBody)
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req, operation.ServeHTTP)

	require.Equal(t, http.StatusInternalServerError, res.Code)
	require.Empty(t, logs.String())
}

func TestHandlerLogsRecoveredPanic(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	handler := httplogger.NewHandler(http.NewRoutePolicy(), log)
	res := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/greeter/say-hello", http.NoBody)

	require.PanicsWithValue(t, "boom", func() {
		handler.ServeHTTP(res, req, func(_ http.ResponseWriter, _ *http.Request) {
			panic("boom")
		})
	})

	require.Contains(t, logs.String(), `"msg":"http: panic"`)
	require.Contains(t, logs.String(), `"level":"ERROR"`)
}

func TestHandlerCollectsPanicWithEarlierError(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	handler := httplogger.NewHandler(http.NewRoutePolicy(), log)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hello", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), req, func(w http.ResponseWriter, req *http.Request) {
		logger.Increment(req.Context(), "items")
		status.RecordError(req.Context(), test.RedactedError("sensitive diagnostic"))
		status.RecordError(req.Context(), runtime.ConvertRecover("boom"))
		w.WriteHeader(http.StatusInternalServerError)
	})

	record := capture.RequireSingleRecord(t)
	require.Equal(t, logger.LevelError, record.Level)
	require.Equal(t, int64(1), record.Attrs["items"].Int64())
	require.Equal(t, "redacted", record.Attrs["request_error"].String())
	require.Contains(t, record.Attrs["error"].String(), "boom")
}

func TestHandlerSuppressesAbortHandlerPanicLog(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	handler := httplogger.NewHandler(http.NewRoutePolicy(), log)
	res := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/greeter/say-hello", http.NoBody)
	streamErr := errors.New("stream aborted")

	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		handler.ServeHTTP(res, req, func(res http.ResponseWriter, req *http.Request) {
			res.WriteHeader(http.StatusOK)
			status.RecordError(req.Context(), streamErr)
			panic(http.ErrAbortHandler)
		})
	})

	require.NotContains(t, logs.String(), `"msg":"http: panic"`)
	require.Contains(t, logs.String(), `"msg":"http: get /greeter/say-hello"`)
	require.Contains(t, logs.String(), `"level":"INFO"`)
	require.Contains(t, logs.String(), `"code":200`)
	require.Contains(t, logs.String(), `"error":"stream aborted"`)
}

func TestRoundTripperLogsTransportError(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	transportErr := errors.New("dial failed")
	transport := &test.ErrorRoundTripper{Err: transportErr}
	rt := httplogger.NewRoundTripper(log, transport)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/users", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.ErrorIs(t, err, transportErr)
	require.Nil(t, res)
	require.Contains(t, logs.String(), `"level":"ERROR"`)
	require.Contains(t, logs.String(), `"error":"dial failed"`)
}

func TestRoundTripperLogsStatusErrorCode(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	err := status.Error(http.StatusTooManyRequests, http.StatusText(http.StatusTooManyRequests))
	transport := &test.ErrorRoundTripper{Err: err}
	rt := httplogger.NewRoundTripper(log, transport)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/users", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.Error(t, err)
	require.Nil(t, res)
	require.Contains(t, logs.String(), `"level":"WARN"`)
	require.Contains(t, logs.String(), `"code":429`)
}

func TestRoundTripperLogsResponse(t *testing.T) {
	tests := []struct {
		name  string
		level string
		code  int
	}{
		{name: "success", code: http.StatusOK, level: "INFO"},
		{name: "client error", code: http.StatusBadRequest, level: "WARN"},
		{name: "server error", code: http.StatusInternalServerError, level: "ERROR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log, logs := test.NewBufferedJSONLogger()
			transport := &test.StatusRoundTripper{Status: tt.code}
			rt := httplogger.NewRoundTripper(log, transport)
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.github.com/repos/alexfalkowski/abgleich?token=secret", http.NoBody)
			require.NoError(t, err)

			res, err := rt.RoundTrip(req)
			require.NoError(t, err)
			require.Equal(t, tt.code, res.StatusCode)
			require.Contains(t, logs.String(), `"level":"`+tt.level+`"`)
			require.Contains(t, logs.String(), `"msg":"http: get api.github.com/repos/alexfalkowski/abgleich"`)
			require.Contains(t, logs.String(), `"system":"http"`)
			require.Contains(t, logs.String(), `"server.address":"api.github.com"`)
			require.Contains(t, logs.String(), `"http.request.method":"get"`)
			require.Contains(t, logs.String(), `"url.path":"/repos/alexfalkowski/abgleich"`)
			require.NotContains(t, logs.String(), `"service":`)
			require.NotContains(t, logs.String(), `"method":`)
			require.NotContains(t, logs.String(), "token=secret")
			require.Contains(t, logs.String(), `"code":`+strconv.Itoa(tt.code))
		})
	}
}

func TestRoundTripperLogsURLTemplate(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	redirectTransport := test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "api.github.com" {
			res := test.ResponseWithStatus(http.StatusFound)
			res.Header.Set(http.LocationKey, "https://example.com/repositories/123")
			return res, nil
		}
		return test.ResponseWithStatus(http.StatusNoContent), nil
	})
	rt := httplogger.NewRoundTripper(log, redirectTransport)
	ctx := httpmeta.WithURLTemplate(t.Context(), "/repos/{owner}/{repo}")
	httpClient := rest.NewClient(&http.Client{Transport: rt}, test.ClientContent)

	require.NoError(t, httpClient.Get(ctx, "https://api.github.com/repos/alexfalkowski/abgleich", rest.Options{}))
	require.Contains(t, logs.String(), `"msg":"http: get api.github.com/repos/{owner}/{repo}"`)
	require.Contains(t, logs.String(), `"url.template":"/repos/{owner}/{repo}"`)
	require.Contains(t, logs.String(), `"url.path":"/repos/alexfalkowski/abgleich"`)
	require.Contains(t, logs.String(), `"msg":"http: get example.com/repositories/123"`)
}

func TestRoundTripperLogsRPCClientMethod(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	rt := httplogger.NewRoundTripper(log, &test.StatusRoundTripper{Status: http.StatusNoContent})
	rpcClient := rpc.NewClient("https://example.com/api/", &http.Client{Transport: rt}, test.ClientContent)
	var res test.Response
	ctx := telemetry.WithRequestExcluded(t.Context())
	require.NoError(t, rpcClient.Post(ctx, "greet.v1.Greeter/SayHello", &test.Request{Name: "Bob"}, &res))
	require.Empty(t, logs.String(), "excluded HTTP client request logs")

	err := rpcClient.Post(t.Context(), "greet.v1.Greeter/SayHello?name=Bob", &test.Request{Name: "Bob"}, &res)

	require.NoError(t, err)
	require.Contains(t, logs.String(), `"msg":"http: greet.v1.Greeter/SayHello"`)
	require.Contains(t, logs.String(), `"service":"greet.v1.Greeter"`)
	require.Contains(t, logs.String(), `"method":"SayHello"`)
	require.Contains(t, logs.String(), `"http.request.method":"post"`)
	require.Contains(t, logs.String(), `"url.path":"/api/greet.v1.Greeter/SayHello"`)
}

func TestHandlerCollectsClientCalls(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	handler := httplogger.NewHandler(http.NewRoutePolicy(), log)
	rt := httplogger.NewRoundTripper(log, &test.StatusSequenceRoundTripper{Codes: []int{http.StatusBadGateway, http.StatusOK}})
	outer, job := log.Start(t.Context(), "outer")
	req := httptest.NewRequestWithContext(outer, http.MethodGet, "/orders", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), req, func(w http.ResponseWriter, req *http.Request) {
		ctx := req.Context()
		logger.Add(ctx, logger.String("order", "123"), logger.String("system", "wrong"))
		for range 2 {
			out, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com/test?hidden=yes", http.NoBody)
			require.NoError(t, err)
			res, err := rt.RoundTrip(out)
			require.NoError(t, err)
			require.NoError(t, res.Body.Close())
		}
		require.Empty(t, capture.Records)
		w.WriteHeader(http.StatusCreated)
	})

	record := capture.RequireSingleRecord(t)
	require.Equal(t, "http: get /orders", record.Message)
	require.Equal(t, "123", record.Attrs["order"].String())
	require.Equal(t, "http", record.Attrs["system"].String())
	require.Equal(t, int64(http.StatusCreated), record.Attrs["code"].Int64())
	calls := record.Group("http")
	require.Len(t, calls, 3)
	require.Equal(t, int64(2), calls["calls"].Int64())
	require.Equal(t, int64(1), calls["errors"].Int64())
	require.Contains(t, calls, "duration")
	job.End()
	require.Len(t, capture.Records, 2)
	require.NotContains(t, capture.Records[1].Attrs, "order")
}
