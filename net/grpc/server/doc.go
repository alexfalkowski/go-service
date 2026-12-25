// Package server manages the gRPC listener and server lifecycle.
//
// Set transport.grpc.address to a network address such as tcp://:9090 or a raw address such as :9090, which uses TCP.
// [github.com/alexfalkowski/go-service/v4/module.Server] starts the listener and shuts it down with the application.
// Register your service through the injected [github.com/alexfalkowski/go-service/v4/net/grpc.ServiceRegistrar].
package server
