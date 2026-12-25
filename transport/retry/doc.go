// Package retry provides shared retry configuration and backoff helpers for HTTP and gRPC clients.
//
// [Config] counts the initial attempt toward the total. Zero or one attempt
// disables retries. Use [Config.MaxRetries] with [WithMaxRetries] to limit
// the number of waits after the first attempt.
//
// [NewBackoff] supports constant, exponential and Fibonacci delays.
// [Config.GetBackoff] defaults to [DefaultBackoff]. The clients apply a
// positive MaxBackoff cap before adding jitter with [WithJitterPercent].
//
// [Do] and [DoValue] retry operations that return an error marked with [RetryableError].
// The HTTP and gRPC adapters decide which operations and failures qualify.
// Both accept [Config] through [github.com/alexfalkowski/go-service/v4/transport/http/retry.NewConfig]
// and [github.com/alexfalkowski/go-service/v4/transport/grpc/retry.NewConfig].
// Unary gRPC calls use [Config.GetTimeout] per attempt. HTTP calls use
// the request context or client timeout.
//
// # Migrating from Backoff.Next
//
// Replace b.Next() with b(attempt), where attempt is the number of retries
// already made. Use b(0) for the first retry wait. Custom backoffs are functions
// of type func(uint64) (time.Duration, bool), using the standard library's
// time.Duration. Each call to [Do] or [DoValue] starts a fresh retry count.
// Use errors.Is to check for the context cause in cancellation errors.
package retry
