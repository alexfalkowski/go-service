package status

import (
	"fmt"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
)

var (
	errorContentType = media.MustParse(media.Error).WithUTF8()
	textContentType  = media.MustParse(media.Text).WithUTF8()
)

const errorHandlerKey = context.Key("http-status-error-handler")

// ErrorHandler can write a response for the status selected by [WriteError].
// Return false, nil without committing the response to use the default body.
// Once committed, return true and any body write error.
type ErrorHandler func(ctx context.Context, res http.ResponseWriter, code int) (bool, error)

// WithErrorHandler returns a context that offers errors to handler before [WriteError]
// or [HandleMuxError] sends its default response. The handler receives the status code
// without the diagnostic cause.
func WithErrorHandler(ctx context.Context, handler ErrorHandler) context.Context {
	return context.WithValue(ctx, errorHandlerKey, handler)
}

// WriteError records err for request-scoped operator diagnostics, then writes its safe response to res.
//
// The first diagnostic is retained. After clearing Content-Length and setting nosniff, WriteError
// offers [Code] to the handler installed by [WithErrorHandler]. By default it writes a plain-text
// `text/error; charset=utf-8` response containing the first safe message in err's chain or the
// default message for that code. Use [SafeError] to retain an internal cause without exposing it to
// the client. WriteError returns a body-write failure without attempting a secondary response.
func WriteError(ctx context.Context, res http.ResponseWriter, err error) error {
	RecordError(ctx, err)
	return writeError(ctx, res, err)
}

func writeError(ctx context.Context, res http.ResponseWriter, err error) error {
	header := res.Header()
	header.Del("Content-Length")
	header.Set("X-Content-Type-Options", "nosniff")

	code := Code(err)
	if handled, writeErr := handleError(ctx, res, code); handled || writeErr != nil {
		return writeErr
	}

	header.Set("Content-Type", errorContentType)
	res.WriteHeader(code)

	_, writeErr := fmt.Fprintln(res, errors.SafeMessage(err, DefaultMessage(code)))
	return writeErr
}

// WriteText writes a plain-text success response to res.
//
// It clears any precomputed Content-Length, sets "Content-Type" to [media.Text] with UTF-8 charset,
// sets "X-Content-Type-Options: nosniff", writes HTTP 200 OK, and emits text followed by
// a trailing newline via [fmt.Fprintln].
//
// If writing the body fails, WriteText returns the write error and does not attempt to write a
// secondary response.
func WriteText(res http.ResponseWriter, text string) error {
	header := res.Header()
	header.Del("Content-Length")
	header.Set("Content-Type", textContentType)
	header.Set("X-Content-Type-Options", "nosniff")

	res.WriteHeader(http.StatusOK)

	_, err := fmt.Fprintln(res, text)
	return err
}

// HandleMuxError adapts [http.NewMuxErrorHandler] to the request's error renderer.
// Route misses use the [WriteError] response. A method mismatch keeps the mux response, including
// its Allow header, unless the renderer writes a replacement.
func HandleMuxError(res http.ResponseWriter, req *http.Request, code int) bool {
	if code == http.StatusNotFound {
		// Let a canceled or expired request take precedence over a synthetic 404.
		err := SafeError(code, nil)
		_ = writeError(req.Context(), res, err)
		RecordError(req.Context(), err)
		return true
	}
	handled, err := handleError(req.Context(), res, code)
	return handled || err != nil
}

func handleError(ctx context.Context, res http.ResponseWriter, code int) (bool, error) {
	handler, _ := ctx.Value(errorHandlerKey).(ErrorHandler)
	if handler == nil {
		return false, nil
	}
	return handler(ctx, res, code)
}
