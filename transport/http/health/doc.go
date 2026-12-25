// Package health exposes the HTTP health probes for a go-service application.
//
// With HTTP enabled, [github.com/alexfalkowski/go-service/v4/module.Server] serves /<name>/healthz, /<name>/livez and /<name>/readyz.
// Register your dependency checks and choose which checks each probe observes. A missing or failing observer returns 503.
// The readiness endpoint also returns 503 during shutdown.
package health
