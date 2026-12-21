package rpc_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/client"
	"github.com/alexfalkowski/go-service/v3/net/http/content/stream"
	"github.com/alexfalkowski/go-service/v3/net/http/media"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/rpc"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/stretchr/testify/require"
)

func TestPostRequiresRequest(t *testing.T) {
	rpcClient := rpc.NewClient("http://example.com", test.NewContentClient(client.WithTimeout(time.MustParseDuration("1s"))))

	var res test.Response
	require.ErrorIs(t, rpcClient.Post(t.Context(), "/hello", nil, &res), rpc.ErrInvalidRequest)
}

func TestPostNamesSpans(t *testing.T) {
	const template = "/jobs/{id}/retry"
	const method = "/jobs.v1.Jobs/Retry"
	ctx := t.Context()
	templated := meta.WithURLTemplate(ctx, template)

	for _, tc := range []struct {
		name  string
		ctx   context.Context
		paths []string
		want  string
	}{
		{"template groups job IDs", templated, []string{"jobs/123/retry", "jobs/456/retry"}, "POST " + template},
		{"template overrides inferred method", meta.WithURLTemplate(ctx, "/jobs/{id}"), []string{"jobs/alpha"}, "POST /jobs/{id}"},
		{"explicit method overrides template and path", meta.WithRPCMethod(templated, method), []string{"other.Service/Run"}, "POST " + method},
		{"explicit method overrides path", meta.WithRPCMethod(ctx, method), []string{"other.Service/Run"}, "POST " + method},
		{"infer method without query", ctx, []string{"jobs.v1.Jobs/Retry?attempt=2"}, "POST " + method},
		{"nested path without hints", ctx, []string{"jobs/123/retry"}, "POST https://example.com/jobs/123/retry"},
		{"numeric ID without hints", ctx, []string{"jobs/123"}, "POST https://example.com/jobs/123"},
		{"numeric service without hints", ctx, []string{"123/Retry"}, "POST https://example.com/123/Retry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exporter := test.EnableIsolatedSpanExporter(t)
			httpClient := test.NewContentClient(client.WithRoundTripper(&test.StatusRoundTripper{Status: http.StatusNoContent}))
			rpcClient := rpc.NewClient("https://example.com/", httpClient)
			for _, path := range tc.paths {
				var res test.Response
				require.NoError(t, rpcClient.Post(tc.ctx, path, &test.Request{}, &res))
			}

			spans := exporter.Spans()
			require.Len(t, spans, len(tc.paths))
			for _, span := range spans {
				require.Equal(t, tc.want, span.Name())
			}
		})
	}
}

func TestPostUsesConfiguredTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.JSON)
		res.WriteHeader(http.StatusOK)
		res.(http.Flusher).Flush()
		<-req.Context().Done()
	}))
	t.Cleanup(server.Close)

	rpcClient := rpc.NewClient(server.URL, test.NewContentClient(client.WithTimeout(time.MustParseDuration("10ms"))),
		rpc.WithClientContentType(media.JSON),
	)
	var res test.Response

	err := rpcClient.Post(t.Context(), "/hello", &test.Request{Name: "Bob"}, &res)

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestPostRequiresNonNilTypedRequest(t *testing.T) {
	client := rpc.NewClient("http://example.com", test.NewContentClient())

	var (
		req *test.Request
		res test.Response
	)

	require.ErrorIs(t, client.Post(t.Context(), "/hello", req, &res), rpc.ErrInvalidRequest)
}

func TestPostRequiresResponse(t *testing.T) {
	client := rpc.NewClient("http://example.com", test.NewContentClient())

	req := &test.Request{Name: "Bob"}
	require.ErrorIs(t, client.Post(t.Context(), "/hello", req, nil), rpc.ErrInvalidResponse)
}

func TestPostRequiresNonNilTypedResponse(t *testing.T) {
	client := rpc.NewClient("http://example.com", test.NewContentClient())

	req := &test.Request{Name: "Bob"}
	var res *test.Response
	require.ErrorIs(t, client.Post(t.Context(), "/hello", req, res), rpc.ErrInvalidResponse)
}

func TestPostUsesAccept(t *testing.T) {
	mux := http.NewServeMux()
	router := http.NewRouter(mux, http.NewRoutePolicy())
	server := rpc.NewServer(router, test.UnaryContent, test.StreamContent, stream.Options{})
	server.Route("/hello", test.SuccessSayHello)

	httpServer := httptest.NewServer(mux)
	t.Cleanup(httpServer.Close)

	client := rpc.NewClient(httpServer.URL, test.NewContentClient(),
		rpc.WithClientContentType(media.JSON),
		rpc.WithClientAccept(media.YAML),
	)
	var res test.Response

	err := client.Post(t.Context(), "/hello", &test.Request{Name: "Bob"}, &res)

	require.NoError(t, err)
	require.Equal(t, "Hello Bob", res.Greeting)
}
