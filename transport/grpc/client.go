package grpc

import (
	"github.com/alexfalkowski/go-service/v3/config/client"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v3/net/grpc/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/breaker"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/retry"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/token"
)

// NewDialOptions builds [grpc.DialOption] values from [ClientOption].
//
// Defaults (see `options()`):
//   - timeout: 30s
//   - request-id generator: uuid
//
// Keepalive defaults:
//   - if keepalive ping or timeout are not set (0), they default to the resolved timeout.
//
// Transport security:
//   - if TLS is requested, TLS config is constructed using the package-registered filesystem (see [Register])
//     to resolve TLS source strings.
//   - otherwise, insecure transport credentials are used.
//     This default is intended for local and in-cluster/container traffic where transport security is provided
//     at the platform boundary; use WithClientTLS for calls outside that trusted boundary.
func NewDialOptions(opts ...ClientOption) ([]grpc.DialOption, error) {
	options := options(opts...)

	if options.keepalivePing == 0 {
		options.keepalivePing = options.timeout
	}

	if options.keepaliveTimeout == 0 {
		options.keepaliveTimeout = options.timeout
	}

	var security grpc.DialOption
	if options.security != nil {
		conf, err := client.NewConfig(fs, options.security)
		if err != nil {
			return nil, err
		}

		security = grpc.WithTransportCredentials(grpc.NewTLS(conf))
	} else {
		security = grpc.WithTransportCredentials(grpc.NewInsecureCredentials())
	}

	cis := UnaryClientInterceptors(opts...)
	sto := streamDialOption(options)
	ops := []grpc.DialOption{
		grpc.WithUserAgent(options.userAgent.String()),
		grpc.WithKeepaliveParams(options.keepalivePing, options.keepaliveTimeout),
		grpc.WithChainUnaryInterceptor(cis...), sto, security,
	}

	if options.compression {
		ops = append(ops, grpc.WithDefaultCallOptions(grpc.UseCompressor("gzip")))
	}

	ops = append(ops, options.opts...)

	return ops, nil
}

// ClientConn is an alias for [grpc.ClientConn].
//
// It is exposed so callers can refer to the concrete connection type without importing the underlying
// gRPC wrapper package directly.
type ClientConn = grpc.ClientConn

// NewClient constructs a gRPC client connection to target.
//
// It uses dial options derived from opts (see [NewDialOptions]) and adds OpenTelemetry stats handling
// when tracing or metrics are enabled.
//
// No I/O is performed during construction; the returned connection connects automatically when it is
// used for RPCs, or when Connect is called explicitly. Connection, resolver, and TLS handshake failures
// surface from RPCs or explicit connection attempts rather than from NewClient itself.
//
// The returned connection should be closed by the caller when no longer needed.
func NewClient(target string, opts ...ClientOption) (*ClientConn, error) {
	dialOptions, err := NewDialOptions(opts...)
	if err != nil {
		return nil, err
	}

	if metrics.IsEnabled() || tracer.IsEnabled() {
		dialOptions = append(dialOptions, grpc.WithStatsHandler(telemetry.NewClientHandler()))
	}

	return grpc.NewClient(target, dialOptions...)
}

// UnaryClientInterceptors builds the unary client interceptor chain derived from opts.
//
// Order matters. Interceptors are appended in the following sequence:
//   - metadata propagation interceptor (user-agent and request-id)
//   - any custom interceptors provided via [WithClientUnaryInterceptors]
//   - a timeout interceptor
//   - optional logging interceptor (when configured)
//   - optional retry interceptor (when configured)
//   - optional limiter interceptor (when configured)
//   - optional circuit breaker interceptor (when enabled via [WithClientBreaker])
//   - optional token injection interceptor (when configured)
//
// The logger wraps retry, limiter, and breaker outcomes so local rejections are recorded.
// Retry wraps the limiter and breaker so each retry attempt consumes quota and breaker capacity.
// Locally marked limiter and breaker rejections terminate without re-entering either control.
// Token injection is inside retry, so each retried unary attempt can generate a fresh token while the
// metadata request id remains stable for the logical RPC.
// The limiter stays before the breaker so local quota denials are not counted as upstream failures.
func UnaryClientInterceptors(opts ...ClientOption) []grpc.UnaryClientInterceptor {
	options := options(opts...)
	unary := []grpc.UnaryClientInterceptor{}

	unary = append(unary, meta.NewClient(options.userAgent, options.generator).UnaryInterceptor())
	unary = append(unary, options.unary...)
	unary = append(unary, grpc.TimeoutUnaryClientInterceptor(options.timeout))

	if options.logger != nil {
		unary = append(unary, logger.NewClient(options.logger).UnaryInterceptor())
	}

	if options.retry != nil {
		unary = append(unary, retry.NewClient(options.retry, options.retryPolicies...).UnaryInterceptor())
	}

	if options.limiter != nil {
		unary = append(unary, options.limiter.UnaryInterceptor())
	}

	if options.breaker != nil {
		unary = append(unary, breaker.NewClient(options.breaker.Options()...).UnaryInterceptor())
	}

	if options.gen != nil {
		unary = append(unary, token.NewClient(options.id, options.gen).UnaryInterceptor())
	}

	return unary
}

func streamDialOption(opts *clientOptions) grpc.DialOption {
	stream := []grpc.StreamClientInterceptor{}
	stream = append(stream, meta.NewClient(opts.userAgent, opts.generator).StreamInterceptor())
	stream = append(stream, opts.stream...)

	if opts.logger != nil {
		stream = append(stream, logger.NewClient(opts.logger).StreamInterceptor())
	}

	// gRPC chains stream interceptors outermost-first, so keep the limiter before token injection
	// to shed over-quota stream opens before token generation does key loading or signing work.
	if opts.limiter != nil {
		stream = append(stream, opts.limiter.StreamInterceptor())
	}

	if opts.gen != nil {
		stream = append(stream, token.NewClient(opts.id, opts.gen).StreamInterceptor())
	}

	return grpc.WithChainStreamInterceptor(stream...)
}
