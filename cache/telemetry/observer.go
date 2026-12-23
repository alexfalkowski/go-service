package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/internal/telemetry/operation"
)

// Observer reports logical reads, fills and writes.
type Observer interface {
	// Hit reports a successfully decoded cache entry.
	Hit()
	// Miss reports a missing or expired cache entry.
	Miss()
	// Write reports a successful store, delete or flush.
	Write()
	// Error reports a failed read, fill or write.
	Error(err error)
}

// FromContext returns the cache observer for the current operation.
// It returns a no-op when the request is excluded or has no operation.
func FromContext(ctx context.Context) Observer {
	if event := operation.FromContext(ctx); event != nil {
		return logObserver{event: event}
	}

	return noop{}
}

type noop struct{}

// Hit ignores cache hits.
func (noop) Hit() {}

// Miss ignores cache misses.
func (noop) Miss() {}

// Write ignores successful writes.
func (noop) Write() {}

// Error ignores cache errors.
func (noop) Error(error) {}
