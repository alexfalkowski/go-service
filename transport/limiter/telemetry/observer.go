package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/internal/telemetry/operation"
)

// Observer reports the remaining quota after a successful store lookup.
type Observer interface {
	// Allowed reports a request admitted by the limiter.
	Allowed(remaining uint64)
	// Denied reports a request rejected by the limiter.
	Denied(remaining uint64)
}

// FromContext returns the limiter observer for the current operation.
// It returns a no-op when the request is excluded or has no operation.
func FromContext(ctx context.Context) Observer {
	if event := operation.FromContext(ctx); event != nil {
		return logObserver{event: event}
	}

	return noop{}
}

type noop struct{}

// Allowed ignores admitted requests.
func (noop) Allowed(uint64) {}

// Denied ignores denied requests.
func (noop) Denied(uint64) {}
