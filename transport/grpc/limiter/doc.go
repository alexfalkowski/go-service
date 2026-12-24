// Package limiter applies rate limits to gRPC requests.
//
// Configure transport.grpc.limiter for incoming requests.
// Use [github.com/alexfalkowski/go-service/v3/transport/grpc.WithClientLimiter] in your downstream client constructor for outgoing requests.
//
// Security note: treat the built-in limiter as a last-resort local protection
// layer, not as the primary production abuse-control mechanism. Prefer an
// external limiter at the edge, gateway, ingress, load balancer, or service-mesh
// boundary for consistent enforcement before requests spend application CPU.
//
// Server-side gRPC limiter interceptors are installed after metadata extraction
// and token verification in the standard transport chain. Requests with
// missing, malformed, or invalid authorization are rejected before they reach
// this limiter; that is intentional and should be handled by an external edge,
// gateway, ingress, load balancer, or service-mesh limiter when those attempts
// need quota enforcement.
//
// Streaming interceptors take one token when a stream opens and also meter
// each RecvMsg and SendMsg operation. Unary interceptors take one token per RPC.
// Client-side denials are locally marked so retry middleware returns them
// terminally. Server-side denials remain ordinary remote ResourceExhausted
// statuses and may be retried by configured clients.
package limiter
