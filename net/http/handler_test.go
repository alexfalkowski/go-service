package http_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/stretchr/testify/require"
)

func TestNewMuxErrorHandler(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusNotFound)
		_, _ = res.Write([]byte("route response"))
	})

	for _, tt := range []struct {
		name   string
		method string
		path   string
		body   string
		code   int
		handle bool
	}{
		{
			name: "replaces mux not found", method: http.MethodGet, path: "/missing", handle: true,
			code: http.StatusNotFound, body: "fallback",
		},
		{
			name: "preserves mux not found when declined", method: http.MethodGet, path: "/missing",
			code: http.StatusNotFound, body: "404 page not found",
		},
		{
			name: "replaces method not allowed", method: http.MethodPost, path: "/hello", handle: true,
			code: http.StatusMethodNotAllowed, body: "fallback",
		},
		{
			name: "preserves method not allowed when declined", method: http.MethodPost, path: "/hello",
			code: http.StatusMethodNotAllowed, body: "Method Not Allowed",
		},
		{
			name: "preserves matched route not found", method: http.MethodGet, path: "/hello", handle: true,
			code: http.StatusNotFound, body: "route response",
		},
		{
			name: "preserves mux redirect to a clean path", method: http.MethodPost, path: "/old/../missing", handle: true,
			code: http.StatusTemporaryRedirect,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := http.NewMuxErrorHandler(mux, test.Pool, func(res http.ResponseWriter, _ *http.Request, code int) bool {
				if !tt.handle {
					return false
				}
				res.WriteHeader(code)
				_, _ = res.Write([]byte("fallback"))
				return true
			})

			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, http.NoBody)
			res := httptest.NewRecorder()
			if tt.code == http.StatusMethodNotAllowed {
				res.Header().Set(http.ContentTypeKey, "application/problem+json")
				res.Header().Set(http.ContentLengthKey, "999")
			}
			handler.ServeHTTP(res, req)

			require.Equal(t, tt.code, res.Code)
			test.RequireTrimmedResponseBody(t, res, tt.body)
			header := res.Result().Header
			switch tt.code {
			case http.StatusTemporaryRedirect:
				require.Equal(t, "/missing", header.Get(http.LocationKey))
			case http.StatusMethodNotAllowed:
				require.Equal(t, "GET, HEAD", header.Get("Allow"))
				require.Equal(t, "text/plain; charset=utf-8", header.Get(http.ContentTypeKey))
				require.Empty(t, header.Get(http.ContentLengthKey))
			}
		})
	}
}
