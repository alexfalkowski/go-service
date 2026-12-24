// Package errors reports OpenTelemetry failures independently of the application's log exporter.
//
// The standard server and client bundles install a process-wide OpenTelemetry error handler at startup.
// Look for error-level messages with an "error" attribute on standard output if spans, metrics or logs stop reaching the collector.
//
// [Handler] uses the configured JSON, text or tint format and writes directly to standard output.
// An exporter failure therefore remains visible even when the application sends its logs through the affected exporter.
package errors
