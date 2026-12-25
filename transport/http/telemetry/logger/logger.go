package logger

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/internal/telemetry/operation"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/runtime"
	"github.com/alexfalkowski/go-service/v4/telemetry"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/time"
	snoop "github.com/felixge/httpsnoop"
)

// Logger is an alias for [github.com/alexfalkowski/go-service/v4/telemetry/logger.Logger].
//
// It is re-exported here so transport-layer code can depend on a single logger type when composing
// middleware.
type Logger = logger.Logger

// NewHandler constructs HTTP server logging middleware.
//
// The returned handler logs the outcome of each request after next has completed, including duration and
// response status code. Registered operation paths (health/metrics/etc.) skip request logging.
func NewHandler(routePolicy *http.RoutePolicy, logger *Logger) *Handler {
	return &Handler{routePolicy: routePolicy, logger: logger}
}

// Handler logs HTTP server requests and responses.
type Handler struct {
	logger      *Logger
	routePolicy *http.RoutePolicy
}

// ServeHTTP logs the request outcome after next completes.
//
// Registered operation paths (health/metrics/etc.) bypass request logging.
//
// Logged attributes include:
//   - system: "http"
//   - http.request.method and url.path: lowercase HTTP verb and request path
//   - http.route: matched route template, when available
//   - service/method: logical names for registered RPC routes with both names in the path
//   - duration: wall-clock elapsed time
//   - code: HTTP response status code
//   - error: the request diagnostic error, when present
//
// Recovered panics are logged at error level with their original diagnostic error.
// If the handler recorded an earlier error, the panic record includes it as request_error.
// An aborted committed stream (see [http.ErrAbortHandler]) produces only the ordinary outcome log.
//
// Log level is derived from the status code:
//   - 4xx → warn
//   - 5xx → error
//   - otherwise → info
func (h *Handler) ServeHTTP(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	ctx := status.WithRequestError(req.Context())
	if h.routePolicy.IsOperation(req) {
		next(res, req.WithContext(ctx))
		return
	}

	message, attrs := serverRequestLog(req, h.routePolicy)
	start := time.Now()
	logOutcome := !telemetry.IsRequestExcluded(ctx)
	ctx = h.logger.StartServerOperation(ctx)

	m := snoop.Metrics{Code: http.StatusOK}
	defer func() {
		if value := recover(); value != nil {
			// A streaming handler that already committed its response aborts via
			// http.ErrAbortHandler (see net/http/content/stream's error contract) so net/http can
			// sever the in-flight connection. That is an intentional, expected outcome of a truncated
			// stream, not a bug, so it must not be logged as a recovered panic — but the request still
			// gets its ordinary outcome log line, carrying the diagnostic error finalizeStream recorded.
			if err, ok := value.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				if logOutcome {
					h.logOutcome(ctx, attrs, message, m, status.RequestError(ctx))
				}
				panic(value)
			}

			h.logPanic(ctx, attrs, runtime.ConvertRecover(value), time.Since(start).String())
			panic(value)
		}
	}()

	if !logOutcome {
		next(res, req.WithContext(ctx))

		if err := status.RequestPanic(ctx); err != nil {
			h.logPanic(ctx, attrs, err, time.Since(start).String())
		}

		return
	}

	m.CaptureMetrics(res, func(res http.ResponseWriter) {
		next(res, req.WithContext(ctx))
	})

	h.finish(ctx, attrs, message, m)
}

func (h *Handler) finish(ctx context.Context, attrs []logger.Attr, message string, m snoop.Metrics) {
	if panicErr := status.RequestPanic(ctx); panicErr != nil {
		code := logger.Int(meta.CodeKey, m.Code)
		h.logPanic(ctx, append(attrs, code), panicErr, m.Duration.String())

		return
	}

	h.logOutcome(ctx, attrs, message, m, status.RequestError(ctx))
}

func (h *Handler) logPanic(ctx context.Context, attrs []logger.Attr, err error, duration string) {
	attrs = append(attrs, logger.String(meta.DurationKey, duration))
	msg := logger.NewMessage("http: panic", err)

	if telemetry.IsRequestExcluded(ctx) {
		h.logger.LogAttrs(ctx, logger.LevelError, msg, attrs...)
		return
	}

	if requestErr := status.RequestError(ctx); requestErr != nil && !errors.Is(requestErr, err) {
		attrs = append(attrs, logger.Any("request_error", requestErr))
	}

	h.logger.LogOutcome(ctx, logger.LevelError, msg, attrs...)
}

func (h *Handler) logOutcome(ctx context.Context, attrs []logger.Attr, message string, m snoop.Metrics, err error) {
	attrs = append(attrs, logger.String(meta.DurationKey, m.Duration.String()))
	attrs = append(attrs, logger.Int(meta.CodeKey, m.Code))

	h.logger.LogOutcome(ctx, codeToLevel(m.Code), logger.NewMessage(message, err), attrs...)
}

// NewRoundTripper constructs HTTP client logging middleware.
//
// The returned RoundTripper logs request outcomes (duration and status) after the underlying transport returns.
func NewRoundTripper(logger *Logger, r http.RoundTripper) *RoundTripper {
	return &RoundTripper{logger: logger, RoundTripper: r}
}

// RoundTripper logs HTTP client requests and responses.
type RoundTripper struct {
	logger *Logger
	http.RoundTripper
}

// RoundTrip delegates to the underlying RoundTripper and logs the request outcome
// unless the request context excludes telemetry.
//
// Within an operation, the call contributes to http.calls and http.duration.
// A transport error or status of 400 or higher also increments http.errors.
//
// A standalone call emits its own record with these fields.
//   - system: "http"
//   - http.request.method, server.address and url.path: lowercase HTTP verb, destination hostname and request path
//   - url.template: path template supplied by the caller, when available
//   - service/method: logical names for explicitly identified RPC calls
//   - duration: wall-clock elapsed time
//   - code: HTTP response status code, or status-bearing transport error code when no response is available
//   - error: transport error (when present)
//
// Log level is derived from the status code:
//   - 4xx → warn
//   - 5xx → error
//   - otherwise → info
//
// If resp is nil and err does not carry a status code, it is treated as HTTP 500 for level selection.
func (r *RoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	if telemetry.IsRequestExcluded(ctx) {
		return r.RoundTripper.RoundTrip(req)
	}

	parent := operation.FromContext(ctx)

	var (
		message string
		attrs   []logger.Attr
	)

	if parent == nil {
		ctx = r.logger.StartClientOperation(ctx)
		if logger.HasOperation(ctx) {
			req = req.WithContext(ctx)
		}

		message, attrs = clientRequestLog(req)
	}

	start := time.Now()
	resp, err := r.RoundTripper.RoundTrip(req)
	elapsed := time.Since(start)

	code := responseCode(resp, err)
	if parent != nil {
		failed := err != nil || code >= http.StatusBadRequest
		parent.Observe("http.calls", elapsed, failed)
	} else {
		attrs = append(attrs, logger.String(meta.DurationKey, elapsed.String()))
		attrs = append(attrs, logger.Int(meta.CodeKey, code))

		r.logger.LogOutcome(ctx, codeToLevel(code), logger.NewMessage(message, err), attrs...)
	}

	return resp, err
}

func responseCode(resp *http.Response, err error) int {
	if resp != nil {
		return resp.StatusCode
	}

	return status.Code(err)
}

func codeToLevel(code int) logger.Level {
	if code >= 400 && code <= 499 {
		return logger.LevelWarn
	}

	if code >= 500 && code <= 599 {
		return logger.LevelError
	}

	return logger.LevelInfo
}
