package test

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/id"
	v1 "github.com/alexfalkowski/go-service/v4/internal/test/greet/v1"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/net/server"
	"github.com/alexfalkowski/go-service/v4/runtime"
	"github.com/alexfalkowski/go-service/v4/telemetry"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v4/transport"
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/debug"
	"github.com/alexfalkowski/go-service/v4/transport/grpc"
	grpclimiter "github.com/alexfalkowski/go-service/v4/transport/grpc/limiter"
	grpctoken "github.com/alexfalkowski/go-service/v4/transport/grpc/token"
	"github.com/alexfalkowski/go-service/v4/transport/http"
	httplimiter "github.com/alexfalkowski/go-service/v4/transport/http/limiter"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	httptoken "github.com/alexfalkowski/go-service/v4/transport/http/token"
	"github.com/alexfalkowski/go-service/v4/transport/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// Server bundles the dependencies required to build HTTP, gRPC, and debug servers for tests.
type Server struct {
	// Lifecycle receives server start and stop hooks.
	Lifecycle signal.Lifecycle
	// Meter provides metrics instrumentation for servers.
	Meter metrics.Meter
	// Verifier verifies inbound transport tokens.
	Verifier token.Verifier
	// Access controls inbound transport authorization.
	Access access.Controller
	// Mux holds HTTP routes registered by tests.
	Mux *http.ServeMux
	// MVC renders registered HTTP error views.
	MVC *mvc.Server
	// RequestFilter optionally excludes telemetry for requests in transport tests.
	RequestFilter *telemetry.RequestFilter
	// RoutePolicy stores route policy used by HTTP middleware.
	RoutePolicy *http.RoutePolicy
	// HTTPServer is populated when RegisterHTTP is true.
	HTTPServer *http.Server
	// Sessions manages browser sessions when configured.
	Sessions *session.Manager
	// GRPCServer is populated when RegisterGRPC is true.
	GRPCServer *grpc.Server
	// GRPCRegistrar registers gRPC services and records method policy.
	GRPCRegistrar *grpc.Registrar
	// GRPCMethodPolicy stores gRPC method behavior used by server middleware.
	GRPCMethodPolicy *grpc.MethodPolicy
	// DebugServer is populated when RegisterDebug is true.
	DebugServer *debug.Server
	// Drain tracks server lifecycle shutdown state.
	Drain *server.Drain
	// TransportConfig configures HTTP and gRPC servers.
	TransportConfig *transport.Config
	// DebugConfig configures the debug server.
	DebugConfig *debug.Config
	// Tracer configures server tracing.
	Tracer *tracer.Config
	// GRPCLimiter limits inbound gRPC requests.
	GRPCLimiter *grpclimiter.Server
	// HTTPLimiter limits inbound HTTP requests.
	HTTPLimiter *httplimiter.Server
	// Logger logs server activity.
	Logger *logger.Logger
	// Generator generates request identifiers.
	Generator id.Generator
	// HTTPHandlers supplies application middleware in registration order.
	HTTPHandlers []http.ChainedHandler
	// RegisterHTTP enables HTTP server construction.
	RegisterHTTP bool
	// RegisterGRPC enables gRPC server construction.
	RegisterGRPC bool
	// VerifierKind selects the server verifier to override.
	VerifierKind auth.Kind
	// RegisterDebug enables debug server construction.
	RegisterDebug bool
}

// Register constructs and registers the enabled servers with the lifecycle.
//
// HTTP, gRPC, and debug servers are created only when their corresponding
// Register* flag is set. The method also wires the shared tracer registration
// and attaches common middleware, token handling, and test service handlers.
func (s *Server) Register() error {
	RegisterTracer(s.Lifecycle, s.Tracer)

	sh := NewShutdowner()
	servers := []*server.Service{}

	if s.RegisterHTTP {
		sessions, err := NewSessionManagerParams(s.Lifecycle, s.TransportConfig.HTTP.Session, s.Logger)
		if err != nil {
			return err
		}
		s.Sessions = session.NewManager(sessions)

		params := http.ServerParams{
			Shutdowner: sh, Mux: s.Mux,
			MVC:       s.MVC,
			Pool:      Pool,
			Config:    s.TransportConfig.HTTP,
			Logger:    s.Logger,
			Limiter:   s.HTTPLimiter,
			Handlers:  s.HTTPHandlers,
			Verifiers: s.httpVerifiers(),
			Sessions:  s.Sessions,
			Access:    s.Access, ID: s.Generator,
			UserAgent: UserAgent, Version: Version,
			RoutePolicy: s.RoutePolicy, RequestFilter: s.RequestFilter,
		}

		httpServer, err := http.NewServer(params)
		if err != nil {
			return err
		}

		s.HTTPServer = httpServer
		s.TransportConfig.HTTP.Address = BoundAddress(s.TransportConfig.HTTP.Address, httpServer.GetService().String())
		servers = append(servers, httpServer.GetService())
	}

	if s.RegisterGRPC {
		params := grpc.ServerParams{
			Shutdowner: sh,
			Config:     s.TransportConfig.GRPC,
			Logger:     s.Logger,
			Verifiers:  s.grpcVerifiers(),
			Access:     s.Access, ID: s.Generator,
			UserAgent: UserAgent, Version: Version,
			Limiter:      s.GRPCLimiter,
			MethodPolicy: s.GRPCMethodPolicy, RequestFilter: s.RequestFilter,
		}

		grpcServer, err := grpc.NewServer(params)
		if err != nil {
			return err
		}

		s.GRPCServer = grpcServer
		s.GRPCRegistrar = grpc.NewRegistrar(grpcServer.ServiceRegistrar(), s.GRPCMethodPolicy)
		s.TransportConfig.GRPC.Address = BoundAddress(s.TransportConfig.GRPC.Address, grpcServer.GetService().String())
		v1.RegisterGreeterServiceServer(s.GRPCRegistrar, NewService())
		servers = append(servers, grpcServer.GetService())
	}

	if s.RegisterDebug {
		debugServer, err := NewDebugServer(s.Lifecycle, s.DebugConfig, s.Logger)
		if err != nil {
			return err
		}

		s.DebugServer = debugServer
		s.DebugConfig.Address = BoundAddress(s.DebugConfig.Address, debugServer.GetService().String())
		servers = append(servers, debugServer.GetService())
	}

	server.Register(server.RegisterParams{Lifecycle: s.Lifecycle, Drain: s.Drain, Services: servers})

	return nil
}

func (s *Server) httpVerifiers() httptoken.VerifierMap {
	verifiers, err := http.NewVerifierMap(http.TokenParams{Config: s.TransportConfig.HTTP, FS: FS, ID: s.Generator, Name: Name})
	runtime.Must(err)

	if s.Verifier != nil {
		if verifiers == nil {
			verifiers = make(httptoken.VerifierMap)
		}
		verifiers[s.VerifierKind] = s.Verifier
	}
	return verifiers
}

func (s *Server) grpcVerifiers() grpctoken.VerifierMap {
	verifiers, err := grpc.NewVerifierMap(grpc.TokenParams{Config: s.TransportConfig.GRPC, FS: FS, ID: s.Generator, Name: Name})
	runtime.Must(err)

	if s.Verifier != nil {
		if verifiers == nil {
			verifiers = make(grpctoken.VerifierMap)
		}
		verifiers[s.VerifierKind] = s.Verifier
	}
	return verifiers
}

// HeaderHandler marks responses that pass through application middleware.
type HeaderHandler struct{}

// ServeHTTP sets the test header before the next handler writes the response.
func (*HeaderHandler) ServeHTTP(rw http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
	rw.Header().Set("X-Test-Middleware", "true")
	next(rw, r)
}

// ErrServer is a [server.Server] test double whose Serve method fails with ErrFailed.
type ErrServer struct{}

// Serve implements [server.Server] and returns ErrFailed.
func (s *ErrServer) Serve() error {
	return ErrFailed
}

// Shutdown implements [server.Server] and always succeeds.
func (s *ErrServer) Shutdown(_ context.Context) error {
	return nil
}

// String returns a stable identifier for logs and assertions.
func (s *ErrServer) String() string {
	return "test"
}

// NoopServer is a [server.Server] test double whose lifecycle methods always succeed.
type NoopServer struct{}

// Serve implements [server.Server] and always succeeds.
func (s *NoopServer) Serve() error {
	return nil
}

// Shutdown implements [server.Server] and always succeeds.
func (s *NoopServer) Shutdown(_ context.Context) error {
	return nil
}

// String returns a stable identifier for logs and assertions.
func (s *NoopServer) String() string {
	return "test"
}

// NewObservableServer returns an ObservableServer with an initialized Done channel.
func NewObservableServer(err, shutdownErr error) *ObservableServer {
	return &ObservableServer{Err: err, ShutdownErr: shutdownErr, Done: make(chan struct{})}
}

// ObservableServer is a [server.Server] test double that records serve and shutdown activity.
type ObservableServer struct {
	Err         error
	ShutdownErr error
	Done        chan struct{}
	Shutdowns   int
}

// Serve closes Done and returns Err.
func (s *ObservableServer) Serve() error {
	close(s.Done)

	return s.Err
}

// Shutdown increments Shutdowns and returns ShutdownErr.
func (s *ObservableServer) Shutdown(_ context.Context) error {
	s.Shutdowns++

	return s.ShutdownErr
}

// String returns a stable identifier for logs and assertions.
func (*ObservableServer) String() string {
	return "test"
}
