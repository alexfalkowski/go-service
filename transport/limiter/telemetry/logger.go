package telemetry

import "github.com/alexfalkowski/go-service/v3/internal/telemetry/operation"

type logObserver struct {
	event *operation.Event
}

// Allowed records the remaining quota after an admitted request.
func (o logObserver) Allowed(remaining uint64) {
	o.recordRemaining(remaining)
}

// Denied records the remaining quota and counts a limiter rejection.
func (o logObserver) Denied(remaining uint64) {
	o.recordRemaining(remaining)
	o.event.Increment("limiter.rejected")
}

func (o logObserver) recordRemaining(remaining uint64) {
	o.event.SetUint64("limiter.remaining", remaining)
}
