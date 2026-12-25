// Package transport runs HTTP and gRPC services with [github.com/alexfalkowski/go-service/v4/module.Server].
//
// Enable a server by adding transport.http or transport.grpc to your configuration. Omit a block to leave that server disabled.
// Register your handlers in your service module. The framework starts the configured listeners, drains requests on shutdown and stops the servers.
//
// Use [github.com/alexfalkowski/go-service/v4/transport/http] for HTTP settings and [github.com/alexfalkowski/go-service/v4/transport/grpc] for gRPC settings.
// Configure transport.debug to serve diagnostic endpoints on a separate listener.
package transport
