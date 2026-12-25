// Package health lets a service choose which checks determine its health, liveness and readiness.
//
// [github.com/alexfalkowski/go-service/v4/module.Server] provides a shared [github.com/alexfalkowski/go-health/v2/server.Server] and manages its lifecycle.
// In your service module, register checks under the service name and select the checks each probe observes.
// Use [Registrations] for a list of checks and [github.com/alexfalkowski/go-service/v4/health/checker] for database and cache checks.
//
// HTTP probes use the observer names healthz, livez and readyz. The standard gRPC health service uses grpc.
package health
