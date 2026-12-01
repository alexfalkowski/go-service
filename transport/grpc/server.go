package grpc

import (
	"cmp"
	"math"

	"github.com/alexfalkowski/go-service/v3/config/server"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/net"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/config"
	grpcmeta "github.com/alexfalkowski/go-service/v3/net/grpc/meta"
	grpcserver "github.com/alexfalkowski/go-service/v3/net/grpc/server"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/runtime"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/token/access"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/limiter"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/recovery"
	grpctelemetry "github.com/alexfalkowski/go-service/v3/transport/grpc/telemetry"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// ServerParams defines dependencies for constructing a gRPC transport [Server].
//
// It is a go-signal parameter struct ([signal.In]) that collects the configuration and optional
// dependencies used to build and run the gRPC server.
//
// Optional fields:
//   - `Logger`: enables server-side RPC outcome logging when non-nil.
//   - `Limiter`: enables server-side rate limiting when non-nil.
//   - `Verifier`: enables server-side token verification when non-nil.
//   - `Access`: enables server-side access control when non-nil.
//   - `Unary`/`Stream`: allow callers to inject additional interceptors (and are optional in DI).
//   - `Options`: allow callers to pass additional raw [grpc.ServerOption] values not modeled by this
//     package (and is optional in DI).
type ServerParams struct {
	signal.In

	// Shutdowner is used by the underlying *[server.Service] to coordinate shutdown.
	Shutdowner signal.Shutdowner

	// ID generates request IDs when one is not already present.
	ID id.Generator

	// Verifier enables server-side token verification when non-nil.
	Verifier token.Verifier

	// Access enables server-side access control when non-nil.
	Access access.Controller

	// Config controls gRPC server enablement, address, timeouts, TLS, and low-level gRPC options.
	Config *Config

	// Logger enables gRPC server logging interceptors when non-nil.
	Logger *logger.Logger

	// RequestFilter holds rules for excluding incoming RPCs from transport telemetry.
	RequestFilter *telemetry.RequestFilter

	// MethodPolicy stores gRPC method behavior used by server middleware.
	MethodPolicy *grpc.MethodPolicy

	// Limiter enables server-side rate limiting when non-nil.
	Limiter *limiter.Server

	// UserAgent is the service user agent used by metadata interceptors.
	UserAgent env.UserAgent

	// Version is the service version reported via metadata interceptors.
	Version env.Version

	// Unary are additional unary server interceptors to append after the standard chain.
	Unary []grpc.UnaryServerInterceptor `optional:"true"`

	// Stream are additional stream server interceptors to append after the standard chain.
	Stream []grpc.StreamServerInterceptor `optional:"true"`

	// Options are additional gRPC server options appended after the built option list.
	//
	// This is an escape hatch for passing options not modeled by this package, such as
	// grpc.InTapHandle, a second grpc.StatsHandler, or grpc.UnknownServiceHandler.
	Options []grpc.ServerOption `optional:"true"`

	// Limit bounds metadata values attached to server spans.
	Limit meta.Limit
}

// NewServer constructs a gRPC transport [Server] when the transport is enabled.
//
// If `params.Config` is disabled, it returns (nil, nil) so that downstream wiring can treat the server
// as not configured.
//
// The constructed server includes:
//   - OpenTelemetry stats handling when tracing or metrics are enabled. The stats handler starts the server
//     span before any interceptor runs, so the metadata interceptor can stamp request metadata onto that span.
//   - A unary interceptor chain that performs metadata extraction/injection, applies the configured
//     server timeout, and optionally logging, token verification, rate limiting, and access control,
//     followed by any user-provided interceptors.
//   - A stream interceptor chain that performs metadata extraction/injection, and optionally logging,
//     token verification, rate limiting, and access control, followed by any user-provided interceptors.
//   - Any params.Options appended last, after the built option list.
//
// TLS:
// If TLS is enabled in config, server credentials are built from `params.Config.TLS`. Certificate/key
// sources may be resolved via the package-registered filesystem (see [Register] in this package).
//
// Inbound size limits:
// params.Config.GetMaxReceiveSize() is applied via [grpc.MaxRecvMsgSize], which caps each inbound unary
// request and each inbound stream message independently.
//
// If the configured address uses an ephemeral port such as `localhost:0`, the actual bound listener address
// is available from the returned server's service (`server.GetService().String()`) after construction.
// params.Config.Address remains the configured value.
func NewServer(params ServerParams) (*Server, error) {
	if !params.Config.IsEnabled() {
		return nil, nil
	}

	opt, err := credsServerOption(fs, params.Config)
	if err != nil {
		return nil, prefix(err)
	}

	options := []grpc.ServerOption{
		unaryServerOption(params, params.Unary...),
		streamServerOption(params, params.Stream...),
		maxReceiveSizeOption(params.Config),
		opt,
	}
	if handler := grpctelemetry.NewHandler(params.MethodPolicy, params.RequestFilter); handler != nil {
		options = append(options, grpc.StatsHandler(handler))
	}
	options = append(options, params.Options...)

	grpcServer := grpc.NewServer(params.Config.Options, options...)
	cfg := &config.Config{Address: cmp.Or(params.Config.Address, net.DefaultAddress("9090"))}

	service, err := grpcserver.NewService("grpc", grpcServer, cfg, params.Logger, params.Shutdowner)
	if err != nil {
		return nil, prefix(err)
	}

	return &Server{server: grpcServer, Service: service}, nil
}

// Server wraps a configured gRPC server and its runnable service wrapper.
//
// The embedded *[grpcserver.Service] provides start/stop orchestration and integrates with the application's
// lifecycle, while the underlying *[grpc.Server] is used as the [grpc.ServiceRegistrar] for registering
// service implementations.
type Server struct {
	server *grpc.Server
	*grpcserver.Service
}

// ServiceRegistrar returns the underlying gRPC service registrar.
//
// This is primarily used for registering generated gRPC services against the server.
// It returns nil if s is nil (for example, when the transport is disabled).
func (s *Server) ServiceRegistrar() grpc.ServiceRegistrar {
	if s == nil {
		return nil
	}
	return s.server
}

// GetService returns the runnable service wrapper.
//
// It returns nil if s is nil (for example, when the transport is disabled).
// This method is commonly used by higher-level wiring to collect enabled server services for lifecycle
// registration (see [github.com/alexfalkowski/go-service/v3/transport.NewServers] and [github.com/alexfalkowski/go-service/v3/net/server.Register]).
func (s *Server) GetService() *grpcserver.Service {
	if s == nil {
		return nil
	}
	return s.Service
}

func unaryServerOption(params ServerParams, interceptors ...grpc.UnaryServerInterceptor) grpc.ServerOption {
	uis := []grpc.UnaryServerInterceptor{
		recovery.NewServer(recoveryHandler).UnaryInterceptor(),
		grpcmeta.NewServer(params.MethodPolicy, params.UserAgent, params.Version, params.ID, params.Limit).UnaryInterceptor(),
		grpc.TimeoutUnaryServerInterceptor(params.Config.GetTimeout()),
	}

	if params.Logger != nil {
		uis = append(uis, logger.NewServer(params.MethodPolicy, params.Logger).UnaryInterceptor())
	}

	uis = append(uis, recovery.NewServer(recoveryHandler).UnaryInterceptor())

	if params.Verifier != nil {
		uis = append(uis, token.NewServer(params.MethodPolicy, params.Verifier, nil).UnaryInterceptor())
	}

	if params.Limiter != nil {
		uis = append(uis, params.Limiter.UnaryInterceptor())
	}

	if params.Access != nil {
		uis = append(uis, token.NewServer(params.MethodPolicy, nil, params.Access).UnaryAccessInterceptor())
	}

	uis = append(uis, interceptors...)

	return grpc.ChainUnaryInterceptor(uis...)
}

func streamServerOption(params ServerParams, interceptors ...grpc.StreamServerInterceptor) grpc.ServerOption {
	sis := []grpc.StreamServerInterceptor{
		recovery.NewServer(recoveryHandler).StreamInterceptor(),
		grpcmeta.NewServer(params.MethodPolicy, params.UserAgent, params.Version, params.ID, params.Limit).StreamInterceptor(),
	}

	if params.Logger != nil {
		sis = append(sis, logger.NewServer(params.MethodPolicy, params.Logger).StreamInterceptor())
	}

	sis = append(sis, recovery.NewServer(recoveryHandler).StreamInterceptor())

	if params.Verifier != nil {
		sis = append(sis, token.NewServer(params.MethodPolicy, params.Verifier, nil).StreamInterceptor())
	}

	if params.Limiter != nil {
		sis = append(sis, params.Limiter.StreamInterceptor())
	}

	if params.Access != nil {
		sis = append(sis, token.NewServer(params.MethodPolicy, nil, params.Access).StreamAccessInterceptor())
	}

	sis = append(sis, interceptors...)

	return grpc.ChainStreamInterceptor(sis...)
}

func recoveryHandler(value any) error {
	return status.SafeError(codes.Internal, runtime.ConvertRecover(value))
}

func maxReceiveSizeOption(cfg *Config) grpc.ServerOption {
	limit := min(cfg.GetMaxReceiveSize().Bytes(), int64(math.MaxInt))

	return grpc.MaxRecvMsgSize(int(limit))
}

func credsServerOption(fs *os.FS, cfg *Config) (grpc.ServerOption, error) {
	if !cfg.TLS.HasKeyMaterial() && !cfg.TLS.HasCA() {
		return grpc.EmptyServerOption{}, nil
	}

	conf, err := server.NewConfig(fs, cfg.TLS)
	if err != nil {
		return grpc.EmptyServerOption{}, err
	}

	return grpc.Creds(grpc.NewTLS(conf)), nil
}

func registrar(server *Server, policy *grpc.MethodPolicy) *grpc.Registrar {
	if server == nil {
		return nil
	}

	return grpc.NewRegistrar(server.ServiceRegistrar(), policy)
}

func serviceRegistrar(registrar *grpc.Registrar) grpc.ServiceRegistrar {
	if registrar == nil {
		return nil
	}

	return registrar
}

func prefix(err error) error {
	return errors.Prefix("grpc", err)
}
