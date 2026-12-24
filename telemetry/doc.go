// Package telemetry configures OpenTelemetry for go-service applications.
//
// Use telemetry.logger, telemetry.metrics and telemetry.tracer to enable logging, metrics and tracing independently.
// The standard bundles configure the exporters at startup and shut them down with the application.
// Pass the request context to downstream calls so logs and spans share the same trace.
//
// [Config.Attributes] attaches plain OpenTelemetry resource labels to configured
// logs, metrics, and traces. These values are not source strings. Fixed
// go-service identity attributes such as service.name and service.version take
// precedence over duplicate configured keys.
//
// # OTLP endpoint security
//
// Logger, metrics, and tracer OTLP exporters may send per-signal Headers fields as outbound request
// headers. When headers are configured, non-loopback "http://" endpoints are rejected to avoid sending
// credential-bearing headers over cleartext transport. Use "https://" for external collectors. Local
// development collectors on "localhost" or loopback IP addresses may use "http://".
// HTTP exporters return redirect responses without following them, so a collector cannot forward configured
// headers to another endpoint.
// HTTP request timeouts and TLS material are configured with each signal's HTTPTimeout and TLS fields; the
// corresponding OpenTelemetry timeout and certificate environment variables are not projected into config.
// OTLP/gRPC exporters use host:port endpoints. Header-bearing remote gRPC endpoints
// require the signal's TLS config; loopback gRPC endpoints may still use cleartext.
//
// OTLP endpoints must be supplied through go-service config fields such as telemetry.logger.endpoint,
// telemetry.metrics.endpoint, and telemetry.tracer.endpoint. Standard OpenTelemetry endpoint environment variables
// such as OTEL_EXPORTER_OTLP_ENDPOINT are not used as fallback sources by this package.
//
// # Global propagation
//
// HTTP and gRPC propagate W3C Trace Context and Baggage by default.
// Set telemetry.propagation.formats to choose tracecontext, baggage, b3 or b3multi. Use none to disable propagation.
package telemetry
