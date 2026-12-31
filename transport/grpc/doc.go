// Package grpc provides gRPC servers and clients for go-service.
//
// # Serving RPCs
//
// Enable transport.grpc and add a service registration function to your application module with signal.Register.
// Request [github.com/alexfalkowski/go-service/v4/net/grpc.ServiceRegistrar] and pass it to the generated registration function along with your service implementation.
// [github.com/alexfalkowski/go-service/v4/module.Server] manages the listener, health service and shutdown. Configure server certificates under transport.grpc.tls.
//
// RPCs are public unless a service or method policy requires authentication.
// Use [github.com/alexfalkowski/go-service/v4/net/grpc.MethodPolicy] during registration to select a token kind and a named permission.
//
// The transport.grpc.timeout setting applies to unary RPCs. Use stream contexts and application deadlines to bound streaming work.
// Graceful shutdown waits for stream handlers without canceling their contexts or interrupting an active receive.
// Arrange for long-lived streams to finish before the shutdown deadline.
//
// # Calling another service
//
// Use [NewClient] in your application's client constructor and pass the connection to your generated client.
// Choose credentials and rate limits for the destination. [WithClientTimeout], [WithClientRetry] and [WithClientBreaker] apply to unary calls only.
// Set a context deadline when opening a stream to limit its lifetime.
package grpc
