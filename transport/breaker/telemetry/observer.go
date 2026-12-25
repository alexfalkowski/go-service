package telemetry

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/telemetry/operation"
)

// Observer reports calls rejected before reaching the downstream service.
type Observer interface {
	// OpenCircuit reports a rejection while the circuit is open.
	OpenCircuit()
	// HalfOpenLimit reports a rejection at the half-open request limit.
	HalfOpenLimit()
}

// FromContext returns the breaker observer for the current operation.
// It returns a no-op when the request is excluded or has no operation.
func FromContext(ctx context.Context) Observer {
	if event := operation.FromContext(ctx); event != nil {
		return logObserver{event: event}
	}

	return noop{}
}

type noop struct{}

// OpenCircuit ignores open circuit rejections.
func (noop) OpenCircuit() {}

// HalfOpenLimit ignores half-open rejections.
func (noop) HalfOpenLimit() {}
