package logger

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/internal/telemetry/operation"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/runtime"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Operation owns completion of a background job or command. Use the context
// returned by [Logger.Start] for all work contributing to the operation.
type Operation struct {
	ctx   context.Context
	log   *Logger
	start time.Time
	name  string
}

// Start starts a root log for a job or command.
// A nested call joins the existing operation and returns a nil handle, safe to
// defer End on. A nil logger or excluded request disables collection.
// Standalone Log and LogAttrs calls continue to emit immediately.
func (l *Logger) Start(ctx context.Context, name string) (context.Context, *Operation) {
	if l == nil || operation.IsRequestExcluded(ctx) || HasOperation(ctx) {
		return ctx, nil
	}

	ctx = operation.WithEvent(ctx)
	return ctx, &Operation{ctx: ctx, log: l, name: name, start: time.Now()}
}

// StartServerOperation starts a separate root for an incoming request.
// A nil logger or excluded request leaves ctx unchanged. Complete the root
// with [Logger.LogOutcome].
func (l *Logger) StartServerOperation(ctx context.Context) context.Context {
	if l == nil {
		return ctx
	}

	return operation.WithEvent(ctx)
}

// StartClientOperation joins the operation in ctx or starts a root for a
// standalone client call. A nil logger or excluded request leaves ctx unchanged.
// Only standalone calls use [Logger.LogOutcome].
func (l *Logger) StartClientOperation(ctx context.Context) context.Context {
	if l == nil || HasOperation(ctx) {
		return ctx
	}

	return operation.WithEvent(ctx)
}

// End completes a successful operation. When deferred directly it logs a panic
// as a failure and re-panics with the original value.
func (o *Operation) End() {
	if o == nil {
		return
	}

	if value := recover(); value != nil {
		o.EndWithError(runtime.ConvertRecover(value))
		panic(value)
	}

	o.EndWithError(nil)
}

// EndWithError completes the root once. A non-nil error bypasses sampling.
// Wait for contributing goroutines before ending the operation.
func (o *Operation) EndWithError(err error) {
	if o == nil {
		return
	}

	msg := NewMessage(o.name, err)
	o.log.LogOutcome(o.ctx, msg.Level(), msg, String(meta.DurationKey, time.Since(o.start).String()))
}

// HasOperation reports whether ctx belongs to an operation. An ended
// operation still owns its context and ignores late updates.
func HasOperation(ctx context.Context) bool {
	return operation.FromContext(ctx) != nil
}

// Observe counts a dependency call and adds elapsed to the group's duration.
// A non-nil err increments the error count and keeps the root on unsampled
// traces. The error text is omitted. Use a stable group name and pass any
// additional diagnostic fields as attributes.
func Observe(ctx context.Context, group string, elapsed time.Duration, err error, attrs ...Attr) {
	operation.FromContext(ctx).Observe(group+".calls", elapsed, err != nil, attrs...)
}

// Add sets fields on the operation in ctx. Reusing a key replaces its value.
// The first dot separates a group from its field. Root outcome, metadata,
// service identity, trace IDs and slog's time, level and msg take precedence
// over both fields and groups. Updates are safe across goroutines and ignored
// outside an operation or after completion. Use stable keys, as the operation
// retains one value per distinct key.
func Add(ctx context.Context, attrs ...Attr) {
	operation.FromContext(ctx).Add(attrs...)
}

// Increment adds one to an operation counter. It follows [Add]'s grouping and lifetime.
func Increment(ctx context.Context, key string) {
	operation.FromContext(ctx).Increment(key)
}

// Duration accumulates elapsed time on the operation and emits a duration string.
// Concurrent calls may sum to more than the root's wall time.
func Duration(ctx context.Context, key string, elapsed time.Duration) {
	operation.FromContext(ctx).Duration(key, elapsed)
}

// LogOutcome completes a transport root with its existing level and fields.
// Successful operations follow the trace sampling decision when available.
// Untraced operations and failures still pass through the configured level.
// Without an operation this behaves like [Logger.LogAttrs].
func (l *Logger) LogOutcome(ctx context.Context, level Level, msg Message, attrs ...Attr) {
	if l == nil {
		return
	}
	if operation.IsRequestExcluded(ctx) {
		return
	}

	event := operation.FromContext(ctx)
	if event == nil {
		l.LogAttrs(ctx, level, msg, attrs...)
		return
	}

	attrs = l.appendAttrs(ctx, msg, attrs)
	if fields, ok := event.Finish(ctx, level, msg.Error, attrs); ok {
		l.Logger.LogAttrs(ctx, level, msg.Text, fields...)
	}
}
