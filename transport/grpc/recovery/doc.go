// Package recovery provides gRPC server interceptors that turn panics into application errors.
//
// The standard gRPC server recovers panics in unary and streaming handlers. Return errors from your handlers for expected failures.
package recovery
