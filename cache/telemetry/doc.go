// Package telemetry reports cache outcomes and instruments Redis clients.
//
// [FromContext] returns the [Observer] for logical cache reads, fills and
// writes. The cache reports these automatically for every driver.
//
// [InstrumentLogging] adds Redis command totals to the current operation log.
// [InstrumentTracing] and [InstrumentMetrics] use the upstream
// [github.com/redis/go-redis/extra/redisotel/v9] helpers for OpenTelemetry.
//
// Use this package when instrumenting [github.com/redis/go-redis/v9] clients that back the go-service
// cache subsystem. Higher-level cache code should generally prefer
// [github.com/alexfalkowski/go-service/v4/cache/driver.NewDriver], which applies this instrumentation automatically for
// the built-in Redis backend.
package telemetry
