package http

import (
	"net/http"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http/telemetry"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/urfave/negroni/v3"
)

// DefaultMaxHeaderBytes is an alias of [http.DefaultMaxHeaderBytes].
const DefaultMaxHeaderBytes = http.DefaultMaxHeaderBytes

// SameSiteLaxMode is an alias of [http.SameSiteLaxMode].
const SameSiteLaxMode = http.SameSiteLaxMode

// TimeFormat is the HTTP time format layout.
//
// It is an alias of [http.TimeFormat].
const TimeFormat = http.TimeFormat

// Client is an alias for [net/http.Client].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type Client = http.Client

// Cookie is an alias for [net/http.Cookie].
type Cookie = http.Cookie

// MaxBytesError is an alias for [net/http.MaxBytesError].
//
// It is returned when MaxBytesReader or MaxBytesHandler observes an inbound request body exceeding
// the configured byte limit.
type MaxBytesError = http.MaxBytesError

// Handler is an alias for [net/http.Handler].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type Handler = http.Handler

// ChainedHandler is an alias for negroni.Handler.
type ChainedHandler = negroni.Handler

// ChainedHandlers is an alias for negroni.Negroni.
type ChainedHandlers = negroni.Negroni

// HandlerFunc is an alias for [net/http.HandlerFunc].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type HandlerFunc = http.HandlerFunc

// Header is an alias for [net/http.Header].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type Header = http.Header

// Request is an alias for [net/http.Request].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type Request = http.Request

// Response is an alias for [net/http.Response].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type Response = http.Response

// ServeMux is an alias for [net/http.ServeMux].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type ServeMux = http.ServeMux

// Server is an alias for [net/http.Server].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type Server = http.Server

// ResponseWriter is an alias for [net/http.ResponseWriter].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type ResponseWriter = http.ResponseWriter

// Flusher is an alias for [net/http.Flusher].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type Flusher = http.Flusher

// ResponseController is an alias for [net/http.ResponseController].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type ResponseController = http.ResponseController

// HTTP2Config is an alias for [net/http.HTTP2Config].
type HTTP2Config = http.HTTP2Config

// RoundTripper is an alias for [net/http.RoundTripper].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type RoundTripper = http.RoundTripper

// Transport is an alias for [net/http.Transport]. Use [NewTransport] for go-service defaults.
type Transport = http.Transport

// DefaultTransport is an alias for [http.DefaultTransport].
var DefaultTransport = http.DefaultTransport

// ErrUseLastResponse is an alias for [http.ErrUseLastResponse].
var ErrUseLastResponse = http.ErrUseLastResponse

// ErrServerClosed is an alias for [http.ErrServerClosed].
var ErrServerClosed = http.ErrServerClosed

// ErrAbortHandler is an alias for [http.ErrAbortHandler].
var ErrAbortHandler = http.ErrAbortHandler

// NoBody is an alias for [http.NoBody].
var NoBody = http.NoBody

// SetCookie adds a Set-Cookie header using [net/http.SetCookie].
func SetCookie(res ResponseWriter, cookie *Cookie) {
	http.SetCookie(res, cookie)
}

// NewRequestWithContext constructs a new outgoing HTTP request with ctx.
//
// This is a thin wrapper around [net/http.NewRequestWithContext]. The returned request is canceled
// when ctx is canceled.
func NewRequestWithContext(ctx context.Context, method, url string, body io.Reader) (*Request, error) {
	return http.NewRequestWithContext(ctx, method, url, body)
}

// NewServeMux constructs a new HTTP request multiplexer.
//
// This is a thin wrapper around [net/http.NewServeMux].
func NewServeMux() *ServeMux {
	return http.NewServeMux()
}

// NewChainedHandlers constructs an HTTP middleware chain.
func NewChainedHandlers(handlers ...ChainedHandler) *ChainedHandlers {
	return negroni.New(handlers...)
}

// MaxBytesHandler wraps h so inbound request bodies are limited to n bytes.
//
// This is a thin wrapper around [net/http.MaxBytesHandler].
func MaxBytesHandler(h Handler, n int64) Handler {
	return http.MaxBytesHandler(h, n)
}

// NewResponseController constructs a ResponseController for rw.
//
// This is a thin wrapper around [net/http.NewResponseController].
func NewResponseController(rw ResponseWriter) *ResponseController {
	return http.NewResponseController(rw)
}

// NewTelemetryHandler wraps handler with OpenTelemetry instrumentation when tracing or metrics are enabled.
func NewTelemetryHandler(handler Handler, operation string) Handler {
	if !metrics.IsEnabled() && !tracer.IsEnabled() {
		return handler
	}

	return telemetry.NewHandler(handler, operation)
}

// StatusText returns the standard HTTP status text for the given status code.
//
// This is a thin wrapper around [net/http.StatusText].
func StatusText(code int) string {
	return http.StatusText(code)
}

// ParseTime parses an HTTP time value.
//
// This is a thin wrapper around [http.ParseTime] and does not change semantics.
func ParseTime(value string) (time.Time, error) {
	return http.ParseTime(value)
}
