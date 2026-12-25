package telemetry

import "github.com/alexfalkowski/go-service/v4/internal/telemetry/operation"

type logObserver struct {
	event *operation.Event
}

// Hit counts a successful cache lookup.
func (o logObserver) Hit() {
	o.event.Increment("cache.hits")
}

// Miss counts a missing or expired cache entry.
func (o logObserver) Miss() {
	o.event.Increment("cache.misses")
}

// Write counts successful cache writes.
func (o logObserver) Write() {
	o.event.Increment("cache.writes")
}

// Error keeps failed cache operations on unsampled traces.
func (o logObserver) Error(err error) {
	if err != nil {
		o.event.RecordFailure("cache")
	}
}
