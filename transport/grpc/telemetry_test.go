package grpc_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/id/uuid"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	v1 "github.com/alexfalkowski/go-service/v3/internal/test/greet/v1"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	grpctelemetry "github.com/alexfalkowski/go-service/v3/net/grpc/telemetry"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/time"
	transportgrpc "github.com/alexfalkowski/go-service/v3/transport/grpc"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRPCServerSkipsSpansAndMetrics(t *testing.T) {
	policy := transportgrpc.NewMethodPolicy()
	policy.Operation(v1.GreeterService_SayHello_FullMethodName)
	filter := telemetry.NewRequestFilter()
	filter.Exclude(func(req telemetry.Request) bool {
		return req.FullMethod == v1.GreeterService_SayHello_FullMethodName
	})

	for _, tc := range []struct {
		name          string
		policy        *transportgrpc.MethodPolicy
		filter        *telemetry.RequestFilter
		secondHandler bool
	}{
		{name: "operation", policy: policy},
		{name: "custom filter", policy: grpc.NewMethodPolicy(), filter: filter},
		{name: "operation with second stats handler", policy: policy, secondHandler: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exporter := test.EnableIsolatedSpanExporter(t)
			params := transportgrpc.ServerParams{ID: uuid.NewGenerator(), MethodPolicy: tc.policy, RequestFilter: tc.filter}
			if tc.secondHandler {
				// The second handler exports spans. Only the built-in handler uses Prometheus.
				params.Options = []grpc.ServerOption{grpc.StatsHandler(grpctelemetry.NewServerHandler())}
			}
			lifecycle := signaltest.NewLifecycle(t)
			_, err := test.NewPrometheusMeterProvider(lifecycle)
			require.NoError(t, err)
			lifecycle.RequireStart()
			t.Cleanup(lifecycle.RequireStop)

			client := newGreeterClient(t, params, &quietGreeter{})
			_, err = client.SayHello(t.Context(), &v1.SayHelloRequest{})
			require.NoError(t, err)

			stream, err := client.SayStreamHello(t.Context())
			require.NoError(t, err)
			_, err = test.SendStreamHello(t, stream, "test")
			require.NoError(t, err)

			metrics := promhttp.Handler()
			require.EventuallyWithT(t, func(collect *assert.CollectT) {
				spans := exporter.Spans()
				names := make([]string, len(spans))
				for i, span := range spans {
					names[i] = span.Name()
				}
				if tc.secondHandler {
					assert.Contains(collect, names, "greet.v1.GreeterService/SayHello", "the second handler can record the excluded RPC")
				} else {
					assert.Equal(collect, []string{"greet.v1.GreeterService/SayStreamHello"}, names)
				}

				scrape := httptest.NewRecorder()
				metrics.ServeHTTP(scrape, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
				assert.Contains(collect, scrape.Body.String(), "SayStreamHello")
				assert.NotContains(collect, scrape.Body.String(), "SayHello")
			}, time.Second.Duration(), (10 * time.Millisecond).Duration())
		})
	}
}

func TestRPCClientSkipsSpansAndMetrics(t *testing.T) {
	t.Setenv("OTEL_SEMCONV_STABILITY_OPT_IN", "")
	reader := test.EnableMetricsReader(t)
	exporter := test.EnableSpanExporter(t)
	params := transportgrpc.ServerParams{ID: uuid.NewGenerator(), MethodPolicy: grpc.NewMethodPolicy()}
	client := newGreeterClient(t, params, test.NewService(), grpc.WithStatsHandler(grpctelemetry.NewClientHandler()))

	ctx := telemetry.WithRequestExcluded(t.Context())
	request := &v1.SayHelloRequest{Name: "test"}
	resp, err := client.SayHello(ctx, request)
	require.NoError(t, err)
	require.Equal(t, "Hello test", resp.GetMessage())
	for _, span := range exporter.Spans() {
		require.NotEqual(t, tracer.SpanKindClient, span.SpanKind(), "excluded RPC client span")
	}
	var excluded metrics.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &excluded))
	for _, scope := range excluded.ScopeMetrics {
		for _, measurement := range scope.Metrics {
			require.NotContains(t, measurement.Name, "rpc.client.", "excluded RPC client metrics")
		}
	}

	resp, err = client.SayHello(t.Context(), request)
	require.NoError(t, err)
	require.Equal(t, "Hello test", resp.GetMessage())
	var spans []string
	for _, span := range exporter.Spans() {
		if span.SpanKind() == tracer.SpanKindClient {
			spans = append(spans, span.Name())
		}
	}
	require.Len(t, spans, 1, "ordinary RPC still exports its client span")
	var included metrics.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &included))
	var measurements []string
	for _, scope := range included.ScopeMetrics {
		for _, measurement := range scope.Metrics {
			measurements = append(measurements, measurement.Name)
		}
	}
	require.Contains(t, measurements, "rpc.client.call.duration", "ordinary RPC still exports client duration")
}

type quietGreeter struct{ test.Service }

// SayHello checks that the service sees the telemetry exclusion.
func (g *quietGreeter) SayHello(ctx context.Context, req *v1.SayHelloRequest) (*v1.SayHelloResponse, error) {
	if !telemetry.IsRequestExcluded(ctx) {
		return nil, errors.New("missing request telemetry exclusion")
	}
	return g.Service.SayHello(ctx, req)
}
