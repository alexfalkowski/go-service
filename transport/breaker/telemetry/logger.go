package telemetry

import "github.com/alexfalkowski/go-service/v4/internal/telemetry/operation"

type logObserver struct {
	event *operation.Event
}

// OpenCircuit counts an open circuit among all breaker rejections.
func (o logObserver) OpenCircuit() {
	o.event.Increment("breaker.rejected")
	o.event.Increment("breaker.open")
}

// HalfOpenLimit counts a rejection while probing a half-open circuit.
func (o logObserver) HalfOpenLimit() {
	o.event.Increment("breaker.rejected")
}
