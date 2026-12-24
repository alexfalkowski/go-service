// Package server manages the lifecycle of the servers in a go-service application.
//
// With [github.com/alexfalkowski/go-service/v3/module.Server], configure the transports your service needs and register your handlers before startup.
// Each [Service] starts its [Server] asynchronously. An unexpected serve error requests application shutdown with os.ExitCodeServeFailure.
//
// During shutdown, the application marks the service as draining before stopping listeners.
// Bound long-running work so handlers can finish before the shutdown deadline. In particular, gRPC graceful shutdown waits for streams without canceling their contexts.
package server
