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
// Use [NewServer] to construct server-side logging interceptors ([Server.UnaryInterceptor] /
// [Server.StreamInterceptor]) and [NewClient] to construct client-side logging interceptors
// ([Client.UnaryInterceptor] / [Client.StreamInterceptor]).
package logger
