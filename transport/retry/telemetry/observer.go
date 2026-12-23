package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/internal/telemetry/operation"
)

// Observer reports attempts made by a retry policy.
type Observer interface {
	// Attempt reports an actual attempt, starting at index zero.
	Attempt(index uint64)
	// Exhausted reports that the last allowed attempt was retryable.
	Exhausted()
}

// FromContext returns the retry observer for the current operation.
// It returns a no-op when the request is excluded or has no operation.
func FromContext(ctx context.Context) Observer {
	if event := operation.FromContext(ctx); event != nil {
		return logObserver{event: event}
	}

	return noop{}
}

type noop struct{}

// Attempt ignores retry attempts.
func (noop) Attempt(uint64) {}

// Exhausted ignores exhausted retries.
func (noop) Exhausted() {}
