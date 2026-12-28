package http

import (
	"cmp"

	"github.com/alexfalkowski/go-service/v4/config/server"
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/id"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/compress"
	"github.com/alexfalkowski/go-service/v4/net/http/config"
	httpmeta "github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	httpserver "github.com/alexfalkowski/go-service/v4/net/http/server"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/telemetry"
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/alexfalkowski/go-service/v4/transport/http/body"
	"github.com/alexfalkowski/go-service/v4/transport/http/internal/middleware"
	"github.com/alexfalkowski/go-service/v4/transport/http/internal/recovery"
	"github.com/alexfalkowski/go-service/v4/transport/http/internal/timeout"
	"github.com/alexfalkowski/go-service/v4/transport/http/limiter"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	httptelemetry "github.com/alexfalkowski/go-service/v4/transport/http/telemetry"
	"github.com/alexfalkowski/go-service/v4/transport/http/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/transport/http/token"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
)

// ServerParams defines dependencies for constructing an HTTP transport [Server].
//
// It is a go-signal parameter struct ([signal.In]) that collects the configuration and optional dependencies used
// to build and run the HTTP server.
//
// Optional fields:
//   - `Logger`: enables server-side request logging middleware when non-nil.
//   - `Limiter`: enables server-side rate limiting middleware when non-nil.
//   - `Verifiers`: supplies bearer verifiers for protected routes.
//   - `Sessions`: verifies browser sessions.
//   - `Access`: authorizes verified identities. A nil controller denies protected requests.
//   - `Handlers`: allows callers to inject additional chained middleware (and is optional in DI).
type ServerParams struct {
	signal.In

	// Shutdowner is used by the underlying *[server.Service] to coordinate shutdown.
	Shutdowner signal.Shutdowner

	// ID generates request IDs when one is not already present.
	ID id.Generator

	// Verifiers maps authentication policies to their configured verifiers.
	Verifiers token.VerifierMap

	// Sessions verifies browser sessions on routes that select [github.com/alexfalkowski/go-service/v4/transport/auth.Session].
	Sessions *session.Manager

	// Access authorizes verified identities. A nil controller denies protected requests.
	Access access.Controller

	// Mux is the HTTP request multiplexer that holds registered routes/handlers.
	Mux *http.ServeMux

	// MVC renders registered HTTP error views, including 404 for unmatched routes.
	MVC *mvc.Server

	// Pool buffers mux-generated 404 and 405 responses until a view is selected.
	Pool *sync.BufferPool

	// Config controls HTTP server enablement, address, timeouts, TLS, and low-level HTTP options.
	Config *Config

	// Logger enables HTTP server logging middleware when non-nil.
	Logger *logger.Logger

	// RequestFilter holds rules for excluding incoming requests from transport telemetry.
	RequestFilter *telemetry.RequestFilter

	// RoutePolicy stores route policy used by transport middleware.
	RoutePolicy *http.RoutePolicy

	// Limiter enables server-side rate limiting middleware when non-nil.
	Limiter *limiter.Server

	// UserAgent is the service user agent used by metadata middleware.
	UserAgent env.UserAgent

	// Version is the service version reported via response headers and/or request context metadata.
	Version env.Version

	// Handlers are additional chained handlers to insert into the middleware chain.
	//
	// These handlers run in order after access control. When authentication or
	// access control is enabled, changing the method, request host or escaped
	// path returns 403. CONNECT requests must also retain their URL host.
	Handlers []ChainedHandler `optional:"true"`

	// Limit bounds metadata values attached to server spans.
	Limit meta.Limit
}

// NewServer constructs an HTTP transport [Server] when the transport is enabled.
//
// If `params.Config` is disabled, it returns (nil, nil) so that downstream wiring can treat the server
// as not configured.
//
// Middleware composition:
//
// When OpenTelemetry tracing or metrics are enabled, the full transport chain is wrapped with HTTP server
// instrumentation so transport-level rejections are observed before the request reaches the mux. This wrapper
// must stay outermost: it starts the server span before the metadata middleware runs, and the metadata
// middleware stamps request metadata onto that span, so reordering would leave the server span without it.
//
// [mvc.Server.ErrorHandler] installs a request-scoped renderer inside instrumentation and before
// metadata extraction so even early [status.WriteError] calls can use registered views.
//
// The server is built using Negroni and composes middleware in this order inside that instrumentation wrapper
// (first listed runs first):
//   - metadata extraction/injection, route-pattern resolution, and response headers ([github.com/alexfalkowski/go-service/v4/net/http/meta])
//   - the unary request timeout from `params.Config.GetTimeout()` and, when write_timeout is omitted,
//     a socket write deadline [github.com/alexfalkowski/go-service/v4/time.DefaultTimeout] later. Routes marked request- or response-streaming
//     in `params.RoutePolicy` keep their stream-specific deadlines.
//   - optional logging ([github.com/alexfalkowski/go-service/v4/transport/http/telemetry/logger]) when `params.Logger` is non-nil
//   - panic recovery that converts a downstream panic into a safe `500 Internal Server Error` response when the
//     response has not already been committed
//   - session or bearer verification using the matched route's authentication kind
//   - optional rate limiting ([github.com/alexfalkowski/go-service/v4/transport/http/limiter]) when `params.Limiter` is non-nil
//   - access control for every protected route, denying access when no policy is configured
//   - inbound request body size limiting ([github.com/alexfalkowski/go-service/v4/transport/http/body]);
//     bidirectional streaming routes (see `params.RoutePolicy`) are never buffered by this middleware and
//     cap each decoded request value independently at the content layer instead (see
//     [github.com/alexfalkowski/go-service/v4/net/http/content/stream.RequestStream.Recv])
//   - optional user-provided handlers (`params.Handlers`, in the order supplied)
//   - gzip compression wrapping the final mux handler, including 404 and 405 fallbacks
//     ([github.com/alexfalkowski/go-service/v4/net/http/compress.GzipHandler] with [http.NewMuxErrorHandler])
//
// When authentication or access control is enabled, mux misses skip both checks and
// user-provided handlers. Rate and body limits still apply before the mux renders a 404 or 405.
//
// Route policy from `params.RoutePolicy` controls middleware bypasses. Registered operation routes
// (health/metrics/etc.) bypass logging, authentication, rate limiting, and access control.
// Ordinary routes without an authentication requirement skip verification and access control. Registered
// bidirectional streaming routes are never buffered by the inbound body middleware (see
// [github.com/alexfalkowski/go-service/v4/transport/http/body.NewHandler]); they keep the
// declared-Content-Length short-circuit but no cumulative mid-stream limit. Response-only streaming
// routes retain the normal cumulative request-body limit.
//
// TLS:
//
// If TLS is enabled, TLS configuration is constructed using the package-registered filesystem dependency
// (see [Register] in this package) to resolve TLS "source strings" (for example `file:` or `env:`).
//
// Inbound size limits:
//
// params.Config.GetMaxReceiveSize() is enforced in this transport stack before downstream handlers read
// from the request body.
//
// If the configured address uses an ephemeral port such as `localhost:0`, the actual bound listener address
// is available from the returned server's service (`server.GetService().String()`) after construction.
// params.Config.Address remains the configured value.
func NewServer(params ServerParams) (*Server, error) {
	if !params.Config.IsEnabled() {
		return nil, nil
	}

	neg := NewChainedHandlers()
	neg.Use(httpmeta.NewHandler(params.UserAgent, params.Version, params.ID, params.Mux, params.Limit))
	neg.Use(timeout.NewHandler(params.RoutePolicy, params.Config.GetTimeout(), params.Config.GetWriteGrace()))

	if params.Logger != nil {
		neg.Use(logger.NewHandler(params.RoutePolicy, params.Logger))
	}

	neg.Use(&recovery.Handler{})

	routes := middleware.RouteParams{
		Mux:         params.Mux,
		RoutePolicy: params.RoutePolicy,
		Verifiers:   params.Verifiers,
	}
	middleware.UseAuthHandler(neg, middleware.AuthParams{RouteParams: routes, Sessions: params.Sessions})

	if params.Limiter != nil {
		neg.Use(limiter.NewHandler(params.RoutePolicy, params.Limiter))
	}

	neg.Use(token.NewAccessHandler(params.RoutePolicy, params.Access))
	neg.Use(body.NewHandler(params.RoutePolicy, params.Config.GetMaxReceiveSize().Bytes()))

	app := middleware.AppParams{RouteParams: routes, Access: params.Access}
	for _, handler := range params.Handlers {
		middleware.UseApplicationHandler(neg, app, handler)
	}

	handler := http.NewMuxErrorHandler(params.Mux, params.Pool, status.HandleMuxError)
	// Middleware copies the request, so bind the renderer again at the mux for path values.
	neg.UseHandler(compress.GzipHandler(params.MVC.ErrorHandler(handler)))

	handler = httptelemetry.NewHandler(params.MVC.ErrorHandler(neg), params.Mux, params.RoutePolicy, params.RequestFilter)
	httpServer := http.NewServer(params.Config.Options, handler)

	cfg, err := newConfig(fs, params.Config)
	if err != nil {
		return nil, prefix(err)
	}

	service, err := httpserver.NewService("http", httpServer, cfg, params.Logger, params.Shutdowner)
	if err != nil {
		return nil, prefix(err)
	}

	return &Server{service}, nil
}

// Server wraps an HTTP server service wrapper.
//
// The embedded *[httpserver.Service] provides start/stop orchestration and integrates with the application's
// lifecycle.
type Server struct {
	*httpserver.Service
}

// GetService returns the runnable service wrapper.
//
// It returns nil if s is nil (for example, when the transport is disabled).
// This method is commonly used by higher-level wiring to collect enabled server services for lifecycle
// registration (see [github.com/alexfalkowski/go-service/v4/transport.NewServers] and [github.com/alexfalkowski/go-service/v4/net/server.Register]).
func (s *Server) GetService() *httpserver.Service {
	if s == nil {
		return nil
	}
	return s.Service
}

func newConfig(fs *os.FS, cfg *Config) (*config.Config, error) {
	config := &config.Config{
		Address: cmp.Or(cfg.Address, net.DefaultAddress("8080")),
	}
	if !cfg.TLS.HasKeyMaterial() && !cfg.TLS.HasCA() {
		return config, nil
	}

	tlsConfig, err := server.NewConfig(fs, cfg.TLS)
	if err != nil {
		return nil, err
	}

	config.TLS = tlsConfig
	return config, nil
}

func prefix(err error) error {
	return errors.Prefix("http", err)
}
