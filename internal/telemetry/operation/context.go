package operation

import "github.com/alexfalkowski/go-service/v4/context"

type operationKey struct{}

type excluded struct{}

// WithRequestExcluded masks the inherited event and prevents new roots.
func WithRequestExcluded(ctx context.Context) context.Context {
	return context.WithValue(ctx, operationKey{}, excluded{})
}

// IsRequestExcluded reports whether the request excludes routine telemetry.
func IsRequestExcluded(ctx context.Context) bool {
	_, ok := ctx.Value(operationKey{}).(excluded)
	return ok
}

// WithEvent installs a fresh event for a root unless the request is excluded.
func WithEvent(ctx context.Context) context.Context {
	if IsRequestExcluded(ctx) {
		return ctx
	}

	return context.WithValue(ctx, operationKey{}, &Event{})
}

// FromContext returns the log event for the current operation, if any.
func FromContext(ctx context.Context) *Event {
	event, _ := ctx.Value(operationKey{}).(*Event)
	return event
}
