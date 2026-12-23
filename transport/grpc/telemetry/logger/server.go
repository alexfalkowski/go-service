package logger

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/method"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/time"
	middleware "github.com/grpc-ecosystem/go-grpc-middleware/v2"
)

// NewServer constructs gRPC server logging interceptors.
func NewServer(policy *method.Policy, log *Logger) *Server {
	return &Server{policy: policy, log: log}
}

// Server provides gRPC server interceptors that log RPC outcomes.
type Server struct {
	log    *Logger
	policy *method.Policy
}

// UnaryInterceptor returns a gRPC unary server interceptor that logs the RPC outcome.
//
// Operation methods bypass logging.
//
// Logged attributes include:
//   - system: "grpc"
//   - service/method: derived from the gRPC full method name
//   - duration: wall-clock elapsed time
//   - code: gRPC status code as a string
//
// Log level is derived from the status code (see [CodeToLevel]). The log message includes the full
// method name.
//
// Operator diagnostics:
// The raw error is intentionally attached to the log record for backend observability. Client-facing
// responses remain controlled by the gRPC status/error path; logs are expected to be protected operator
// telemetry.
func (s *Server) UnaryInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if s.policy.IsOperation(info.FullMethod) || telemetry.IsRequestExcluded(ctx) {
			return handler(ctx, req)
		}

		ctx = s.log.StartServerOperation(ctx)
		start := time.Now()
		resp, err := handler(ctx, req)

		s.finish(ctx, info.FullMethod, time.Since(start), err)

		return resp, err
	}
}

// StreamInterceptor returns a gRPC stream server interceptor that logs the RPC outcome.
//
// Operation methods bypass logging.
//
// Logged attributes include:
//   - system: "grpc"
//   - service/method: derived from the gRPC full method name
//   - duration: wall-clock elapsed time
//   - code: gRPC status code as a string
//
// Log level is derived from the status code (see [CodeToLevel]). The log message includes the full
// method name.
//
// Operator diagnostics:
// The raw error is intentionally attached to the log record for backend observability. Client-facing
// responses remain controlled by the gRPC status/error path; logs are expected to be protected operator
// telemetry.
func (s *Server) StreamInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx := stream.Context()
		if s.policy.IsOperation(info.FullMethod) || telemetry.IsRequestExcluded(ctx) {
			return handler(srv, stream)
		}

		ctx = s.log.StartServerOperation(ctx)
		if logger.HasOperation(ctx) {
			stream = &middleware.WrappedServerStream{ServerStream: stream, WrappedContext: ctx}
		}

		start := time.Now()
		err := handler(srv, stream)

		s.finish(ctx, info.FullMethod, time.Since(start), err)

		return err
	}
}

func (s *Server) finish(ctx context.Context, fullMethod string, elapsed time.Duration, err error) {
	service, method := grpc.ParseServiceMethod(fullMethod)
	code := status.Code(err)

	s.log.LogOutcome(ctx, CodeToLevel(code), logger.NewMessage(message(fullMethod), err),
		logger.String(meta.DurationKey, elapsed.String()),
		logger.String(meta.SystemKey, "grpc"),
		logger.String(meta.ServiceKey, service),
		logger.String(meta.MethodKey, method),
		logger.String(meta.CodeKey, code.String()))
}
