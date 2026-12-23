package logger

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/internal/telemetry"
	"github.com/alexfalkowski/go-service/v3/internal/telemetry/operation"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-sync"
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

// StreamInterceptor records one outcome when the RPC finishes, including
// failures while opening the stream. Calls whose contexts exclude telemetry
// skip logging for the life of the stream.
//
// Within an operation, the stream contributes to grpc.calls and grpc.duration.
// A failed stream also increments grpc.errors.
//
// A standalone stream emits its own record with these fields.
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
func (c *Client) StreamInterceptor() grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, conn *grpc.ClientConn, fullMethod string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		if c.log == nil || operation.IsRequestExcluded(ctx) {
			return streamer(ctx, desc, conn, fullMethod, opts...)
		}

		ctx, parent := c.start(ctx)
		start := time.Now()

		var once sync.Once
		finish := func(err error) {
			once.Do(func() {
				c.finish(ctx, parent, conn.Target(), fullMethod, time.Since(start), err)
			})
		}

		client := &clientStream{finish: finish}
		// A caller's OnFinish can end the parent operation.
		opts = append([]grpc.CallOption{grpc.OnFinish(client.onFinish)}, opts...)
		stream, err := streamer(ctx, desc, conn, fullMethod, opts...)
		if err != nil {
			// Local middleware can reject the call before gRPC installs the callback.
			finish(err)
			return stream, err
		}

		client.ClientStream = stream
		return client, nil
	}
}

// A limiter can reject a message after gRPC receives it, or cancel the
// underlying RPC before returning the local error. Wait for in-flight sends
// and receives to report that error before accepting the wire outcome.
type clientStream struct {
	grpc.ClientStream
	terminal error
	finish   func(error)
	active   int
	mu       sync.Mutex
	pending  bool
}

// SendMsg reports a local rejection before returning it to the caller.
func (s *clientStream) SendMsg(m any) error {
	return s.message(s.ClientStream.SendMsg, m)
}

// RecvMsg reports a local rejection before returning it to the caller.
func (s *clientStream) RecvMsg(m any) error {
	return s.message(s.ClientStream.RecvMsg, m)
}

func (s *clientStream) message(call func(any) error, m any) error {
	s.mu.Lock()
	s.active++
	s.mu.Unlock()

	err := call(m)
	if status.IsLocalError(err) {
		s.finish(err)
	}

	s.mu.Lock()
	s.active--
	// Cancellation can unblock RecvMsg before OnFinish runs. SendMsg may
	// return EOF while the final RPC status is still waiting for RecvMsg.
	if !s.pending && err != nil && !errors.Is(err, io.EOF) {
		s.terminal = err
		s.pending = true
	}
	ready, terminal := s.active == 0 && s.pending, s.terminal
	s.mu.Unlock()

	if ready {
		s.finish(terminal)
	}

	return err
}

func (s *clientStream) onFinish(err error) {
	s.mu.Lock()
	if s.active > 0 {
		s.terminal = err
		s.pending = true
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()

	s.finish(err)
}
