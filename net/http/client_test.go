package http_test

import (
	"net/http/httptrace"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry"
	"github.com/alexfalkowski/go-service/v4/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"github.com/stretchr/testify/require"
)

func TestClientRecordsNetworkChildSpans(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)
	client := http.NewClient(test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "session-proof", req.Header.Get("X-Csrf-Token"))

		// A custom transport can serialize the request before acquiring a connection.
		require.NoError(t, req.Write(io.Discard))
		clientTrace := httptrace.ContextClientTrace(req.Context())
		require.NotNil(t, clientTrace)
		clientTrace.DNSStart(httptrace.DNSStartInfo{Host: req.URL.Hostname()})
		clientTrace.DNSDone(httptrace.DNSDoneInfo{})
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	}), 0)
	parent := tracer.NewSpanContext(tracer.SpanContextConfig{
		TraceID:    tracer.TraceID{1},
		SpanID:     tracer.SpanID{2},
		TraceFlags: tracer.FlagsSampled,
		Remote:     true,
	})
	ctx := tracer.ContextWithRemoteSpanContext(t.Context(), parent)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/installation/repositories?per_page=100", http.NoBody)
	require.NoError(t, err)
	req.Header.Set("X-Csrf-Token", "session-proof")
	res, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	spans := make(map[string]tracer.ReadOnlySpan)
	for _, span := range exporter.Spans() {
		spans[span.Name()] = span
	}
	request := spans["GET https://api.github.com/installation/repositories?per_page=100"]
	require.NotNil(t, request)
	require.Equal(t, tracer.SpanKindClient, request.SpanKind())
	require.Equal(t, parent, request.Parent())
	require.Contains(t, request.Attributes(), attributes.Key("http.request.header.x-csrf-token").String("****"))
	for _, name := range []string{"http.headers", "http.send", "http.dns"} {
		child := spans[name]
		require.NotNil(t, child, name)
		require.Equal(t, request.SpanContext(), child.Parent(), name)
	}
}

func TestClientPropagatesExcludedRequestsWithoutRecording(t *testing.T) {
	reader := test.EnableMetricsReader(t)
	exporter := test.EnableSpanExporter(t)
	propagator, err := telemetry.NewPropagator(nil)
	require.NoError(t, err)

	const traceparent = "00-00000000000000000000000000000001-0000000000000002-01"
	client := http.NewClient(test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/excluded" {
			require.Equal(t, traceparent, req.Header.Get("Traceparent"))
			require.Equal(t, "region=west", req.Header.Get("Baggage"))
			require.Nil(t, httptrace.ContextClientTrace(req.Context()))
		}
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	}), 0)
	ctx := propagator.Extract(telemetry.WithRequestExcluded(t.Context()), telemetry.HeaderCarrier{
		"Traceparent": {traceparent}, "Baggage": {"region=west"},
	})
	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{
		{name: "excluded", ctx: ctx},
		{name: "included", ctx: t.Context()},
	} {
		req, err := http.NewRequestWithContext(tc.ctx, http.MethodGet, "https://example.com/"+tc.name, http.NoBody)
		require.NoError(t, err, tc.name)
		res, err := client.Do(req)
		require.NoError(t, err, tc.name)
		require.NoError(t, res.Body.Close(), tc.name)
		require.Empty(t, req.Header, "outbound propagation must not mutate caller headers")
		var result metrics.ResourceMetrics
		require.NoError(t, reader.Collect(t.Context(), &result), tc.name)
		if tc.name == "excluded" {
			require.Empty(t, exporter.Spans(), "excluded HTTP request spans")
			require.Empty(t, result.ScopeMetrics, "excluded HTTP request metrics")
		} else {
			require.Len(t, exporter.Spans(), 1, "ordinary HTTP request span")
			require.NotEmpty(t, result.ScopeMetrics, "ordinary HTTP request metrics")
		}
	}
}

func TestClientNamesSpansByOperation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		method    string
		target    string
		template  string
		rpcMethod string
		want      []string
	}{
		{
			name: "without hints", method: http.MethodGet, target: "https://api.github.com/installation/repositories?per_page=100",
			want: []string{"GET https://api.github.com/installation/repositories?per_page=100"},
		},
		{
			name: "escaped path and explicit port", method: http.MethodGet, target: "https://user@example.com:8443/files/a%2Fb#section",
			want: []string{"GET https://example.com:8443/files/a%2Fb"},
		},
		{
			name: "with a template", method: http.MethodGet, target: "http://example.com/repos/team/project", template: "/repos/{owner}/{repo}",
			want: []string{"GET /repos/{owner}/{repo}"},
		},
		{
			name: "RPC method takes precedence", method: http.MethodPost, target: "http://example.com/greet.v1.GreeterService/SayHello",
			template: "/{service}/{method}", rpcMethod: "/greet.v1.GreeterService/SayHello",
			want: []string{"POST /greet.v1.GreeterService/SayHello"},
		},
		{
			name: "invalid RPC hint uses the template", method: http.MethodPost, target: "http://example.com/repos/team/project",
			template: "/repos/{owner}/{repo}", rpcMethod: "/invalid",
			want: []string{"POST /repos/{owner}/{repo}"},
		},
		{
			name: "redirect uses the destination URL", method: http.MethodPost, target: "http://example.com/redirect", template: "/redirect",
			want: []string{"POST /redirect", "GET http://example.com/target"},
		},
		{
			name: "non-standard method", method: "PROPFIND", target: "http://example.com/repos/team/project",
			want: []string{"HTTP http://example.com/repos/team/project"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exporter := test.EnableIsolatedSpanExporter(t)
			client := http.NewClient(test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/redirect" {
					return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": {"/target"}}, Body: http.NoBody}, nil
				}
				return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
			}), 0)
			ctx := meta.WithURLTemplate(t.Context(), tc.template)
			ctx = meta.WithRPCMethod(ctx, tc.rpcMethod)
			req, err := http.NewRequestWithContext(ctx, tc.method, tc.target, http.NoBody)
			require.NoError(t, err)

			res, err := client.Do(req)
			require.NoError(t, err)
			require.NoError(t, res.Body.Close())

			spans := exporter.Spans()
			names := make([]string, len(spans))
			for i, span := range spans {
				names[i] = span.Name()
			}
			require.Equal(t, tc.want, names)
		})
	}
}

func TestClosingRoundTripperClosesBodyWhenRequested(t *testing.T) {
	t.Parallel()

	rt := http.ClosingRoundTripper(func(*http.Request) (*http.Response, error, bool) {
		return nil, io.ErrUnexpectedEOF, true
	})
	body := &test.TrackedBody{Reader: strings.NewReader("body")}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", body)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.True(t, body.Closed)
}

func TestClosingRoundTripperLeavesDelegatedBodyOpen(t *testing.T) {
	t.Parallel()

	rt := http.ClosingRoundTripper(func(*http.Request) (*http.Response, error, bool) {
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}}, nil, false
	})
	body := &test.TrackedBody{Reader: strings.NewReader("body")}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", body)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.False(t, body.Closed)
}
