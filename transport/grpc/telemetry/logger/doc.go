// Package logger provides gRPC logging interceptors and wiring for go-service.
//
// This package integrates request/response logging into gRPC servers and clients via interceptors.
// Server interceptors skip operation methods such as gRPC health checks.
// Each server RPC owns a summary. Nested client calls contribute to it and
// a client call without a parent owns its summary.
// A stream contributes once at its terminal status. Excluded requests skip logging.
//
// Logged attributes include system ("grpc"), service/method (derived from the full method name),
// duration, and gRPC status code. Log level is derived from the status code (see CodeToLevel).
//
// Pass the injected logger to [github.com/alexfalkowski/go-service/v3/transport/grpc.WithClientLogger] and forward the request context.
package logger
