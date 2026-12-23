package telemetry

import "github.com/alexfalkowski/go-service/v3/internal/telemetry/operation"

type logObserver struct {
	event *operation.Event
}

// Attempt counts each attempt and distinguishes retries from the initial attempt.
func (o logObserver) Attempt(index uint64) {
	o.event.Increment("retry.attempts")

	if index > 0 {
		o.event.Increment("retry.count")
	}
}

// Exhausted counts a retry policy that ran out of attempts.
func (o logObserver) Exhausted() {
	o.event.Increment("retry.exhausted")
}
