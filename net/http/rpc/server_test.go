package rpc_test

import (
	"bufio"
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/encoding/json"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/content/stream"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/rpc"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/stretchr/testify/require"
)

func TestStreamRouteRejectsHTTP1(t *testing.T) {
	router, mux, _ := test.NewHTTPRouter()
	server := rpc.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})

	server.StreamRoute("/hello", func(_ context.Context, _ *rpc.RequestStream[test.Request, test.Response]) error {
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

func TestRouteAppliesRouteOptions(t *testing.T) {
	router, mux, policy := test.NewHTTPRouter()
	server := rpc.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})

	server.Route("/hello", test.SuccessSayHello, http.WithRouteOperation(), http.WithRouteAuth(auth.None), http.WithRouteCacheControl("private, no-cache"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hello", strings.NewReader(`{"Name":"Bob"}`))
	req.Header.Set(http.ContentTypeKey, media.JSON)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	require.Equal(t, http.StatusOK, res.Code)

	require.Equal(t, "private, no-cache", res.Result().Header.Get(http.CacheControlKey))
	require.True(t, policy.IsOperation(req))
	require.True(t, policy.IsUnauthenticated(req))
	require.True(t, policy.IsRPC(req), "unary RPC should retain its RPC identity")
	require.False(t, policy.IsRequestStreaming(req))
	require.False(t, policy.IsResponseStreaming(req))
}

func TestStreamRouteRecvAndSendOverHTTP2(t *testing.T) {
	router, mux, policy := test.NewHTTPRouter()
	server := rpc.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})

	server.StreamRoute("/hello", func(_ context.Context, stream *rpc.RequestStream[test.Request, test.Response]) error {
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
	}, http.WithRouteOperation(), http.WithRouteAuth(auth.None), http.WithRouteCacheControl("private, no-cache"))

	body := "{\"Name\":\"Bob\"}\n{\"Name\":\"Alice\"}\n"
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hello", strings.NewReader(body))
	req.ProtoMajor = 2
	req.Header.Set(http.ContentTypeKey, media.NDJSON)
	req.Header.Set(http.AcceptKey, media.NDJSON)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "private, no-cache", res.Result().Header.Get(http.CacheControlKey))
	require.True(t, policy.IsOperation(req))
	require.True(t, policy.IsUnauthenticated(req))
	require.True(t, policy.IsRPC(req), "streaming RPC should retain its RPC identity")
	require.True(t, policy.IsRequestStreaming(req))
	require.True(t, policy.IsResponseStreaming(req))

	scanner := bufio.NewScanner(res.Body)
	require.Equal(t, "Hello Bob", decodeGreeting(t, scanner))
	require.Equal(t, "Hello Alice", decodeGreeting(t, scanner))
	require.False(t, scanner.Scan())
}

func decodeGreeting(t *testing.T, scanner *bufio.Scanner) string {
	t.Helper()

	require.True(t, scanner.Scan())

	var res map[string]any
	require.NoError(t, json.Unmarshal(scanner.Bytes(), &res))

	greeting, _ := res["Greeting"].(string)
	return greeting
}
