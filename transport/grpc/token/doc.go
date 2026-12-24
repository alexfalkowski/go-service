// Package token authenticates gRPC calls and supplies bearer tokens for outbound RPCs.
//
// Configure transport.grpc.token for incoming calls. The gRPC server verifies the token on each protected unary RPC and when a protected stream opens.
// Explicit token kinds selected through [github.com/alexfalkowski/go-service/v3/net/grpc/method.Policy.SetAuth]
// or [github.com/alexfalkowski/go-service/v3/net/grpc/method.Policy.SetServiceAuth] require a matching transport.access grant.
// Methods using the transport default check grants only when transport.access is configured.
//
// Read the verified subject with [github.com/alexfalkowski/go-service/v3/meta.UserID] in your handler.
// For an outbound client, use [github.com/alexfalkowski/go-service/v3/transport/grpc.WithClientTokenGenerator] with the destination's generator.
package token
