// Package tracer provides OpenTelemetry tracing for go-service applications.
//
// Set telemetry.tracer.kind to otlp to export traces. An omitted tracer configuration or an empty kind leaves tracing disabled.
// The standard bundles install the process-wide provider. [IsEnabled] reports whether tracing is active.
//
// The provider attaches the host ID, service name, version and deployment environment to the resource.
// These identity attributes take precedence over custom resource attributes with the same keys.
//
// # Manual spans
//
// Use [NewTracer] with [GetProvider] to obtain a [Tracer] scoped to a service
// name and version. Call Tracer.Start with the request context to create a
// child span, pass the returned context to downstream work, and call Span.End
// when the work finishes. [WithSpanKind] and [WithAttributes] describe the
// operation. Use [WithNewRoot] when the operation requires its own trace.
//
// # Metadata on spans
//
// The provider installs a span processor that copies request/service metadata
// from the context onto each span as it starts (see [Meta]), so spans created
// by any instrumentation (server, database, cache, ...) carry the same context
// used to correlate them with logs. The server/root span is created before that
// metadata is available, so the transport metadata middleware stamps it
// directly. Metadata values use telemetry.metadata.max_value_size, which
// defaults to 1,024 bytes; full values remain in the request context and on
// transport metadata.
//
// This package does not configure propagation. Propagation is configured at the top-level
// telemetry package ([github.com/alexfalkowski/go-service/v3/telemetry.RegisterPropagation]), which sets the global
// TextMapPropagator used for context extraction/injection on supported transports
// (HTTP/gRPC) when instrumentation uses the global propagator.
//
// # Lifecycle behavior
//
// Register appends hooks to the provided lifecycle:
//   - OnStart: starts the OTLP exporter.
//   - OnStop: shuts down the tracer provider and exporter.
//
// Shutdown errors are intentionally ignored to avoid blocking other lifecycle stop hooks.
//
// # Configuration
//
// The supported kind is "otlp". Unknown non-empty kinds cause Register to return
// ErrNotFound.
//
// [Config.Protocol] selects the OTLP transport protocol. The empty value uses
// OTLP/HTTP. Set "grpc" to use OTLP/gRPC with a host:port endpoint.
//
// [Config.Sampler] optionally configures head sampling. When omitted, Register
// preserves the OpenTelemetry SDK default sampler and SDK sampler environment
// handling. When set, it overrides those defaults.
//
// [Config.BatchTimeout], [Config.ExportTimeout], [Config.MaxQueueSize], and
// [Config.MaxExportBatchSize] tune the batch span processor used for OTLP
// export. Zero values preserve the OpenTelemetry SDK defaults.
// [Config.HTTPTimeout] bounds OTLP/HTTP export requests. [Config.TLS] configures
// TLS for OTLP/HTTPS and OTLP/gRPC exporters.
//
// The exporter request headers are provided by [Config.Headers]. Header values may be
// configured as go-service "source strings" (for example "env:NAME", "file:/path", or a
// literal value) and are resolved by [github.com/alexfalkowski/go-service/v3/telemetry/header.Map.Secrets] or
// [github.com/alexfalkowski/go-service/v3/telemetry/header.Map.MustSecrets] by the consumer that projects configuration before
// constructing exporters.
//
// When [Config.Headers] is non-empty, non-loopback "http://" OTLP endpoints are
// rejected to avoid sending credential-bearing headers over cleartext transport.
// Use "https://" for external collectors. Local development collectors on
// "localhost" or loopback IP addresses may use "http://".
// Header-bearing remote OTLP/gRPC endpoints require [Config.TLS]; loopback gRPC
// endpoints may still use cleartext.
package tracer
