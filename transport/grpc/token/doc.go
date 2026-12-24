// Package token authenticates gRPC calls and supplies bearer tokens for outbound RPCs.
//
// Configure transport.grpc.token for incoming calls. The gRPC server verifies the token on each protected unary RPC and when a protected stream opens.
// When transport.access is configured, the server checks the subject's grant for the full method before calling your handler.
//
// Read the verified subject with [github.com/alexfalkowski/go-service/v3/meta.UserID] in your handler.
// For an outbound client, use [github.com/alexfalkowski/go-service/v3/transport/grpc.WithClientTokenGenerator] with the destination's generator.
package token
