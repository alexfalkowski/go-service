// Package health exposes the standard grpc.health.v1.Health service.
//
// With gRPC enabled, [github.com/alexfalkowski/go-service/v3/module.Server] registers the health service automatically.
// Choose the dependency checks for each service's grpc observer. Clients can use Check, List and Watch to inspect serving status.
package health
