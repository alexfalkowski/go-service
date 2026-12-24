// Package retry controls retries for unary gRPC calls.
//
// Enable retries with [github.com/alexfalkowski/go-service/v3/transport/grpc.WithClientRetry] in your downstream client constructor.
// By default, retries cover methods starting with Get or List and calls carrying a request ID. Deduplicate writes by request ID because all attempts share it.
//
// RetryInfo handling: when a retryable gRPC status error includes google.rpc RetryInfo with a retry_delay
// greater than the minimum jittered backoff that will precede the next attempt, the error is returned without
// another attempt. The comparison uses the backoff for that attempt, including growth from the configured strategy.
// Missing, zero, or shorter retry_delay values do not suppress a retry.
//
// Locally produced client-control errors marked by `net/grpc/status.LocalError` are
// terminal. An unmarked response with the same gRPC code remains governed by
// the configured retry codes.
package retry
