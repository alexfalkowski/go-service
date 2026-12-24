// Package breaker configures circuit breakers for outbound HTTP requests and unary gRPC calls.
//
// Choose consecutive_failures to open the breaker after an unbroken run of failures.
// To open it based on the failure rate over an interval, set failure_ratio and min_requests. When both policies are present, failure_ratio takes precedence.
//
// Set timeout to control how long the breaker stays open and max_requests to limit concurrent half-open probes.
// HTTP tracks failures separately for each method and host. gRPC tracks them by full method name.
package breaker
