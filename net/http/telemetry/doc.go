// Package telemetry provides OpenTelemetry instrumentation for HTTP requests.
//
// Enable tracing or metrics in your service configuration. The standard HTTP transport instruments incoming requests and outbound calls automatically.
// Pass the incoming request context to downstream calls to preserve the trace. Wrapping an instrumented client a second time can record each call twice.
//
// [NewHandler] records incoming requests and [NewTransport] records outbound requests.
// [NewClientTrace] and [WithClientTrace] integrate HTTP client trace events with OpenTelemetry.
// The service's telemetry configuration controls exporters, sampling and propagation.
package telemetry
