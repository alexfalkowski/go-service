// Package logger provides HTTP logging middleware and wiring for go-service.
//
// This package integrates request/response logging into HTTP servers (handler middleware)
// and HTTP clients (RoundTripper middleware). Registered operation paths (health/metrics/etc.)
// bypass server-side request logging.
//
// Each server request owns a summary. Nested client calls contribute to it
// and a client call without a parent owns its summary. Excluded requests skip ordinary request logging.
//
// Start with [NewHandler] for server-side logging and [NewRoundTripper] for client-side logging.
package logger
