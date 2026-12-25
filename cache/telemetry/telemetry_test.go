package telemetry_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/cache/telemetry"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	requesttelemetry "github.com/alexfalkowski/go-service/v4/telemetry"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestRedisInstrumentationExcludesRequestsAndOmitsKeys(t *testing.T) {
	log, capture := test.NewCaptureLogger()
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

	telemetry.InstrumentLogging(client)
	require.NoError(t, telemetry.InstrumentTracing(client))
	stopMetrics := make(chan struct{})
	require.NoError(t, telemetry.InstrumentMetrics(client, stopMetrics))
	t.Cleanup(func() { close(stopMetrics) })

	ctx, job := log.Start(t.Context(), "cache")
	require.Error(t, client.Ping(requesttelemetry.WithRequestExcluded(ctx)).Err())
	for _, span := range exporter.Spans() {
		require.NotEqual(t, "ping", span.Name(), "excluded Redis command span")
	}
	require.NotContains(t, test.MetricNames(t, reader), "db.client.connections.use_time", "excluded Redis command timing")

	const secretKey = "secret-cache-key"
	require.Error(t, client.Get(ctx, secretKey).Err())
	job.End()

	record := capture.RequireSingleRecord(t)
	fields := record.Group("redis")
	require.Equal(t, int64(1), fields["count"].Int64())
	require.Equal(t, int64(1), fields["errors"].Int64())
	require.Contains(t, fields, "duration")
	require.NotContains(t, record.Attrs["redis"].String(), secretKey)

	require.Contains(t, test.MetricNames(t, reader), "db.client.connections.use_time", "ordinary Redis commands still emit metrics")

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
