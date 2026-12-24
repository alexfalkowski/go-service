// Package metrics exposes application and runtime measurements through OpenTelemetry.
//
// Set telemetry.metrics.kind to otlp or prometheus. Request a [Meter] in your constructor to record measurements under the service name and version.
// The standard bundles manage the process-wide provider and collect runtime, host and Linux filesystem metrics when enabled.
//
// # Application metrics
//
// Use a [Meter] to create observable instruments with [WithUnit] and [WithDescription].
// Register a [Callback] with those instruments and report measurements through its
// [Observer], using [WithAttributes] to attach attributes to individual measurements.
// Call Unregister on the returned [Registration] when the instruments are no longer needed.
//
// Omit telemetry.metrics to disable collection. The standard bundles then supply a no-op meter.
//
// # Exporters / readers
//
// [Config.Kind] selects the reader/exporter implementation. This package typically supports:
//
//   - "otlp": uses an OTLP metrics exporter and a periodic reader.
//   - "prometheus": uses the Prometheus exporter/reader with a namespace derived from
//     the service name.
//
// If [Config.Kind] is unknown, NewReader returns [ErrNotFound].
//
// For "otlp", [Config.Interval] and [Config.Timeout] configure the periodic
// reader export cadence. Zero values preserve the OpenTelemetry SDK defaults.
// [Config.MaxExportBatchSize] caps the number of metric data points per export
// request for both OTLP transports. A zero value lets the OpenTelemetry SDK
// read the cap from OTEL_METRIC_EXPORT_MAX_BATCH_SIZE.
// [Config.Protocol] selects the OTLP transport protocol. The empty value uses
// OTLP/HTTP. Set "grpc" to use OTLP/gRPC with a host:port endpoint.
// [Config.HTTPTimeout] bounds OTLP/HTTP export requests, and [Config.TLS]
// configures TLS for OTLP/HTTPS and OTLP/gRPC exporters.
//
// For "prometheus", [Config.Prometheus] optionally shapes exporter output by
// dropping unit/counter suffixes, the target_info metric, or the scope-info
// labels. A nil value preserves the default OpenTelemetry-conventional output.
//
// # OTLP endpoint security
//
// When [Config.Headers] is non-empty, non-loopback "http://" OTLP endpoints are
// rejected to avoid sending credential-bearing headers over cleartext transport.
// Use "https://" for external collectors. Local development collectors on
// "localhost" or loopback IP addresses may use "http://".
// Header-bearing remote OTLP/gRPC endpoints require [Config.TLS]; loopback gRPC
// endpoints may still use cleartext.
//
// # Resource attributes
//
// When enabled, the meter provider is configured with a resource that includes standard
// service identity attributes:
//
//   - host.id
//   - service.name
//   - service.version
//   - deployment.environment.name
//
// These values come from go-service env types provided via DI.
// Additional configured resource attributes are also attached, with the fixed
// identity attributes taking precedence on duplicate keys.
//
// # Lifecycle behavior
//
// The reader and provider register lifecycle hooks to shut down cleanly on application
// stop. Provider shutdown errors are intentionally ignored to avoid blocking other stop
// hooks.
package metrics
