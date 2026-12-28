package rest_test

import (
	"bufio"
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/encoding/json"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/content/stream"
	"github.com/alexfalkowski/go-service/v4/net/http/content/unary"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/rest"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/http/body"
	"github.com/stretchr/testify/require"
)

func TestGetAcceptsUnaryHandler(t *testing.T) {
	router, mux, policy := test.NewHTTPRouter()
	server := rest.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})

	var handler unary.Handler[test.Response] = func(context.Context) (*test.Response, error) {
		return &test.Response{Greeting: "Hello Bob"}, nil
	}
	server.Get("/hello", handler, http.WithRouteOperation(), http.WithRouteAuth(auth.None), http.WithRouteCacheControl("private, no-cache"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hello", http.NoBody)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "private, no-cache", res.Result().Header.Get(http.CacheControlKey))
	require.True(t, policy.IsOperation(req))
	require.True(t, policy.IsUnauthenticated(req))
}

func TestStreamGetSendsValuesAndMarksRouteStreaming(t *testing.T) {
	router, mux, policy := test.NewHTTPRouter()
	server := rest.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})

	server.StreamGet("/hello", func(_ context.Context, stream *rest.Stream[test.Response]) error {
		if err := stream.Send(&test.Response{Greeting: "Hello Bob"}); err != nil {
			return err
		}

		return stream.Send(&test.Response{Greeting: "Hello Alice"})
	}, http.WithRouteOperation(), http.WithRouteAuth(auth.None), http.WithRouteCacheControl("private, no-cache"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hello", http.NoBody)
	req.Header.Set(http.AcceptKey, media.NDJSON)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, media.NDJSON, res.Header().Get(http.ContentTypeKey))
	require.Equal(t, "private, no-cache", res.Result().Header.Get(http.CacheControlKey))
	require.True(t, policy.IsOperation(req))
	require.True(t, policy.IsUnauthenticated(req))
	require.False(t, policy.IsRequestStreaming(req))
	require.True(t, policy.IsResponseStreaming(req))

	scanner := bufio.NewScanner(res.Body)
	require.Equal(t, "Hello Bob", decodeGreeting(t, scanner))
	require.Equal(t, "Hello Alice", decodeGreeting(t, scanner))
	require.False(t, scanner.Scan())
}

func TestStreamRouteLimitsRequestBody(t *testing.T) {
	router, mux, policy := test.NewHTTPRouter()
	server := rest.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})

	called := false
	server.StreamRoute("POST /hello", func(context.Context, *rest.Stream[test.Response]) error {
		called = true
		return nil
	}, http.WithRouteOperation(), http.WithRouteAuth(auth.None))

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "/hello", &test.UnknownLengthReader{Reader: strings.NewReader(strings.Repeat("a", 100))})
	require.NoError(t, err)
	_, req.Pattern = mux.Handler(req)
	req.Header.Set(http.AcceptKey, media.NDJSON)
	res := httptest.NewRecorder()

	body.NewHandler(policy, 64).ServeHTTP(res, req, mux.ServeHTTP)

	require.Equal(t, http.StatusRequestEntityTooLarge, res.Code)
	require.False(t, called)
	require.True(t, policy.IsOperation(req))
	require.True(t, policy.IsUnauthenticated(req))
	require.False(t, policy.IsRequestStreaming(req))
	require.True(t, policy.IsResponseStreaming(req))
}

func TestStreamPostRejectsHTTP1(t *testing.T) {
	router, mux, _ := test.NewHTTPRouter()
	server := rest.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})

	server.StreamPost("/hello", func(_ context.Context, _ *rest.RequestStream[test.Request, test.Response]) error {
		return nil
	})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hello", http.NoBody)
	req.ProtoMajor = 1
	req.Header.Set(http.ContentTypeKey, media.NDJSON)
	req.Header.Set(http.AcceptKey, media.NDJSON)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusHTTPVersionNotSupported, res.Code)
}

func TestStreamPostPutPatchRecvAndSendOverHTTP2(t *testing.T) {
	router, mux, policy := test.NewHTTPRouter()
	server := rest.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})

	tests := []struct {
		name   string
		method string
		call   func(string, stream.RequestHandler[test.Request, test.Response], ...http.RouteOption)
	}{
		{name: "post", method: http.MethodPost, call: server.StreamPost[test.Request, test.Response]},
		{name: "put", method: http.MethodPut, call: server.StreamPut[test.Request, test.Response]},
		{name: "patch", method: http.MethodPatch, call: server.StreamPatch[test.Request, test.Response]},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.call("/hello", func(_ context.Context, stream *rest.RequestStream[test.Request, test.Response]) error {
				for {
					req, err := stream.Recv()
					if err != nil {
						if stream.IsFinished(err) {
							return nil
						}

						return err
					}

					if err := stream.Send(&test.Response{Greeting: "Hello " + req.Name}); err != nil {
						return err
					}
				}
			})

			body := "{\"Name\":\"Bob\"}\n{\"Name\":\"Alice\"}\n"
			req := httptest.NewRequestWithContext(t.Context(), tt.method, "/hello", strings.NewReader(body))
			req.ProtoMajor = 2
			req.Header.Set(http.ContentTypeKey, media.NDJSON)
			req.Header.Set(http.AcceptKey, media.NDJSON)
			res := httptest.NewRecorder()

			mux.ServeHTTP(res, req)

			require.Equal(t, http.StatusOK, res.Code)
			require.True(t, policy.IsRequestStreaming(req))
			require.True(t, policy.IsResponseStreaming(req))

			scanner := bufio.NewScanner(res.Body)
			require.Equal(t, "Hello Bob", decodeGreeting(t, scanner))
			require.Equal(t, "Hello Alice", decodeGreeting(t, scanner))
			require.False(t, scanner.Scan())
		})
	}
}

func decodeGreeting(t *testing.T, scanner *bufio.Scanner) string {
	t.Helper()

	require.True(t, scanner.Scan())

	var res map[string]any
	require.NoError(t, json.Unmarshal(scanner.Bytes(), &res))

	greeting, _ := res["Greeting"].(string)
	return greeting
}
