package logger

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/telemetry"
	"github.com/alexfalkowski/go-service/v4/internal/telemetry/operation"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/grpc"
	"github.com/alexfalkowski/go-service/v4/net/grpc/status"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/time"
)

// NewClient constructs gRPC client logging interceptors.
func NewClient(log *Logger) *Client {
	return &Client{log: log}
}

// Client provides gRPC client interceptors that log RPC outcomes.
type Client struct {
	log *Logger
}

// UnaryInterceptor returns a gRPC unary client interceptor that logs the RPC outcome.
// Calls whose contexts exclude telemetry skip logging.
//
// Within an operation, the call contributes to grpc.calls and grpc.duration.
// A failed call also increments grpc.errors.
//
// A standalone call emits its own record with these fields.
//   - system: "grpc"
//   - service/method: derived from the gRPC full method name
//   - duration: wall-clock elapsed time
//   - code: gRPC status code as a string
//
// Log level is derived from the status code (see [CodeToLevel]).
//
// The log message prefixes the target address and full method (for example, `conn.Target()+fullMethod`).
//
// Operator diagnostics:
// The raw error is intentionally attached to the log record for backend observability. Logs are expected
// to be protected operator telemetry.
//
// Target logging:
// The raw gRPC client target is intentionally included to identify the configured downstream endpoint in
// operator logs. Client targets are expected to be configuration-controlled service addresses and must not
// contain credentials, tokens, request data, or other secrets.
func (c *Client) UnaryInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, fullMethod string, req, resp any, conn *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if operation.IsRequestExcluded(ctx) {
			return invoker(ctx, fullMethod, req, resp, conn, opts...)
		}

		ctx, parent := c.start(ctx)
		start := time.Now()
		err := invoker(ctx, fullMethod, req, resp, conn, opts...)

		c.finish(ctx, parent, conn.Target(), fullMethod, time.Since(start), err)

		return err
	}
}

func (c *Client) start(ctx context.Context) (context.Context, bool) {
	if logger.HasOperation(ctx) {
		return ctx, true
	}
	return telemetry.WithGRPCClientSpan(c.log.StartClientOperation(ctx)), false
}

func (c *Client) finish(ctx context.Context, parent bool, target, fullMethod string, elapsed time.Duration, err error) {
	if parent {
		logger.Observe(ctx, "grpc", elapsed, err)
	} else {
		ctx = telemetry.GRPCClientContext(ctx)
		code := status.Code(err)
		service, method := grpc.ParseServiceMethod(fullMethod)
		c.log.LogOutcome(ctx, CodeToLevel(code), logger.NewMessage(message(target+fullMethod), err),
			logger.String(meta.DurationKey, elapsed.String()),
			logger.String(meta.SystemKey, "grpc"),
			logger.String(meta.ServiceKey, service),
			logger.String(meta.MethodKey, method),
			logger.String(meta.CodeKey, code.String()))
	}
}
