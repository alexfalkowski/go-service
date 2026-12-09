package status

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/runtime"
)

const requestErrorKey = context.Key("http-status-request-error")

type requestError struct {
	err      error
	panicErr error
}

// WithRequestError returns a context that captures the request diagnostic error.
//
// HTTP logging middleware uses the captured error to attach operator diagnostics to the request log while
// [WriteError] continues to render only the safe client message.
func WithRequestError(ctx context.Context) context.Context {
	return context.WithValue(ctx, requestErrorKey, &requestError{})
}

// RequestError returns the captured request diagnostic error for ctx.
//
// It returns nil when ctx was not prepared with [WithRequestError] or no error was written.
func RequestError(ctx context.Context) error {
	state, _ := ctx.Value(requestErrorKey).(*requestError)
	if state == nil {
		return nil
	}

	return state.err
}

// RequestPanic returns the most recent recorded error that wraps [runtime.ErrRecovered],
// or nil if the request has no recorded panic.
func RequestPanic(ctx context.Context) error {
	state, _ := ctx.Value(requestErrorKey).(*requestError)
	if state == nil {
		return nil
	}

	return state.panicErr
}

// RecordError captures err for request-scoped operator diagnostics without writing a response.
//
// It retains the first error for [RequestError] and the latest recovered panic for [RequestPanic].
// It does nothing when ctx was not prepared with [WithRequestError].
func RecordError(ctx context.Context, err error) {
	state, _ := ctx.Value(requestErrorKey).(*requestError)
	if err == nil || state == nil {
		return
	}
	if state.err == nil {
		state.err = err
	}
	if errors.Is(err, runtime.ErrRecovered) {
		state.panicErr = err
	}
}
