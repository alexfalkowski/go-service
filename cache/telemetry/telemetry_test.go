package telemetry_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/cache/telemetry"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/strings"
	requesttelemetry "github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestInstrumentTracingDisablesRawCommandStatements(t *testing.T) {
	reader := test.EnableMetricsReader(t)
	exporter := test.EnableSpanExporter(t)

	client := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  (10 * time.Millisecond).Duration(),
		ReadTimeout:  (10 * time.Millisecond).Duration(),
		MaxRetries:   0,
		WriteTimeout: (10 * time.Millisecond).Duration(),
	})
	t.Cleanup(func() {
		require.NoError(t, client.Close())
	})

	require.NoError(t, telemetry.InstrumentTracing(client))
	stopMetrics := make(chan struct{})
	require.NoError(t, telemetry.InstrumentMetrics(client, stopMetrics))
	t.Cleanup(func() { close(stopMetrics) })

	ctx := requesttelemetry.WithRequestExcluded(t.Context())
	require.Error(t, client.Ping(ctx).Err())
	for _, span := range exporter.Spans() {
		require.NotEqual(t, "ping", span.Name(), "excluded Redis command span")
	}
	var excluded metrics.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &excluded))
	for _, scope := range excluded.ScopeMetrics {
		for _, measurement := range scope.Metrics {
			require.NotEqual(t, "db.client.connections.use_time", measurement.Name, "excluded Redis command timing")
		}
	}

	const secretKey = "secret-cache-key"
	require.Error(t, client.Get(t.Context(), secretKey).Err())
	var included metrics.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &included))
	var recorded []string
	for _, scope := range included.ScopeMetrics {
		for _, measurement := range scope.Metrics {
			recorded = append(recorded, measurement.Name)
		}
	}
	require.Contains(t, recorded, "db.client.connections.use_time", "ordinary Redis commands still emit metrics")

	spans := exporter.Spans()
	spanNames := make([]string, 0, len(spans))
	for _, span := range spans {
		spanNames = append(spanNames, span.Name())
		for _, attr := range span.Attributes() {
			require.NotEqual(t, "db.statement", string(attr.Key))
			require.NotEqual(t, "db.query.text", string(attr.Key))
			require.False(t, strings.Contains(attr.Value.AsString(), secretKey), "redis trace attribute leaked command key")
		}
	}
	require.Contains(t, spanNames, "get", "ordinary Redis commands still emit spans")
}
