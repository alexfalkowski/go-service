package health

import (
	health "github.com/alexfalkowski/go-health/v2/server"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-signal/v2"
)

// NewServer constructs a go-health server and wires it into the application lifecycle.
//
// It starts the underlying go-health server on application start and stops it on application stop.
// This makes the health server's lifetime match the go-signal application lifetime, without requiring callers
// to manually start/stop it. The returned server is the shared observer/registration store used by
// transport-specific health endpoint wiring. Checks run with request telemetry excluded.
func NewServer(lc signal.Lifecycle) *health.Server {
	server := health.NewServer()

	lc.Append(signal.Hook{
		OnStart: func(ctx context.Context) error {
			return server.Start(telemetry.WithRequestExcluded(ctx))
		},
		OnStop: server.Stop,
	})

	return server
}
