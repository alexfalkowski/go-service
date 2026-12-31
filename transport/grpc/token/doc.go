// Package token authenticates gRPC calls and supplies bearer tokens for outbound RPCs.
//
// Configure transport.grpc.token for incoming calls. The gRPC server verifies the token on each protected unary RPC and when a protected stream opens.
// Explicit token kinds selected through [github.com/alexfalkowski/go-service/v4/net/grpc/method.Policy.SetAuth]
// or [github.com/alexfalkowski/go-service/v4/net/grpc/method.Policy.SetServiceAuth] require a grant for the selected permission under transport.access.policy.
// Without a method or service policy, the server skips verification and access control.
//
// Read the verified subject with [github.com/alexfalkowski/go-service/v4/meta.UserID] in your handler.
// For an outbound client, use [github.com/alexfalkowski/go-service/v4/transport/grpc.WithClientTokenGenerator] with the destination's generator.
package token
