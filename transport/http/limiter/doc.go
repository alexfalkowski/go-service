// Package limiter applies rate limits to HTTP requests.
//
// Configure transport.http.limiter for incoming requests.
// Use [github.com/alexfalkowski/go-service/v4/transport/http.WithClientLimiter] in your downstream client constructor for outgoing requests.
//
// Security note: treat the built-in limiter as a last-resort local protection
// layer, not as the primary production abuse-control mechanism. Prefer an
// external limiter at the edge, gateway, ingress, load balancer, or service-mesh
// boundary for consistent enforcement before requests spend application CPU.
//
// The standard HTTP transport rejects malformed authorization headers before
// rate limiting. Routes that require token verification also reject missing or
// invalid tokens before the limiter runs. Use an external limiter to put quotas
// on those attempts.
//
// Route misses skip token verification and consume the default quota unless
// the path is exempt. The service-method keys separate missed paths from
// matched routes. With "user-id", misses share the empty user ID bucket even
// when the request carries a bearer token.
package limiter
