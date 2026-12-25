package telemetry

import (
	"github.com/alexfalkowski/go-service/v4/internal/telemetry"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
)

// InstrumentLogging adds Redis command counts, durations and errors to the
// current operation log. It skips connection handshakes and pipelines, treats
// missing keys as successful commands and omits command arguments.
func InstrumentLogging(client redis.UniversalClient) {
	client.AddHook(operationHook{})
}

// InstrumentTracing instruments a Redis client for OpenTelemetry tracing.
//
// This is a thin wrapper around [redisotel.InstrumentTracing] with raw command
// statement capture disabled.
//
// The provided client is modified in place to emit tracing data for supported
// Redis operations. Contexts marked with a telemetry exclusion skip recording.
func InstrumentTracing(client redis.UniversalClient) error {
	return redisotel.InstrumentTracing(client,
		redisotel.WithDBStatement(false),
		redisotel.WithTracerProvider(telemetry.NewRequestTracerProvider(tracer.GetProvider())),
	)
}

// InstrumentMetrics instruments a Redis client for OpenTelemetry metrics.
//
// This is a thin wrapper around [redisotel.InstrumentMetrics] that unregisters
// observable callbacks when closeChan is closed.
//
// The provided client is modified in place to emit Redis client metrics.
// Operation measurements skip contexts marked with a telemetry exclusion.
func InstrumentMetrics(client redis.UniversalClient, closeChan chan struct{}) error {
	return redisotel.InstrumentMetrics(client,
		redisotel.WithCloseChan(closeChan),
		redisotel.WithMeterProvider(telemetry.NewRequestMeterProvider(metrics.GetMeterProvider())),
	)
}
