// Package telemetry provides OpenTelemetry instrumentation for gRPC calls.
//
// Enable tracing or metrics in your service configuration. The standard gRPC transport installs the server and client stats handlers.
// Pass the RPC context to downstream calls so they remain part of the same trace.
//
// [NewServerHandler] and [NewClientHandler] observe the RPC lifecycle through the OpenTelemetry gRPC instrumentation.
// The service's telemetry configuration controls exporters, sampling and propagation.
package telemetry
