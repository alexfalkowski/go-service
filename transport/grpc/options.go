package grpc

import (
	tls "github.com/alexfalkowski/go-service/v3/crypto/tls/config"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/id/uuid"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/breaker"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/limiter"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/retry"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/token"
)

// ClientOption configures gRPC client construction.
//
// Client options are applied when building dial options (see [NewDialOptions]) and when assembling
// interceptor chains (see [UnaryClientInterceptors]).
//
// Most options are orthogonal and can be combined. Some options enable behavior by providing a non-nil
// dependency (for example, retries are enabled when [WithClientRetry] provides a non-nil config).
type ClientOption interface {
	apply(opts *clientOptions)
}

type clientOptions struct {
	gen              token.Generator
	generator        id.Generator
	breaker          *breaker.Config
	security         *tls.Config
	retry            *retry.Config
	logger           *logger.Logger
	limiter          *limiter.Client
	userAgent        env.UserAgent
	id               env.UserID
	opts             []grpc.DialOption
	unary            []grpc.UnaryClientInterceptor
	stream           []grpc.StreamClientInterceptor
	retryPolicies    []retry.Policy
	keepalivePing    time.Duration
	keepaliveTimeout time.Duration
	timeout          time.Duration
	compression      bool
}

type clientOptionFunc func(*clientOptions)

func (f clientOptionFunc) apply(o *clientOptions) {
	f(o)
}

// WithClientCompression enables gzip compression for gRPC client calls.
//
// This option appends a default call option that requests the "gzip" compressor. The server must also be
// configured to accept gzip-compressed requests for this to have any effect.
func WithClientCompression() ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.compression = true
	})
}

// WithClientTokenGenerator enables client-side token injection interceptors.
//
// The client attaches a bearer to outgoing metadata for unary and streaming RPCs.
// JWT and PASETO use the full method name and user id. Opaque clients read a
// provisioned bearer.
//
// Unary token generation runs inside the retry interceptor, so retryable unary calls may generate one
// token per attempt. Streaming calls are not retried by the standard client chain and generate one token
// when the stream is opened.
func WithClientTokenGenerator(id env.UserID, gen token.Generator) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.id = id
		o.gen = gen
	})
}

// WithClientTimeout sets the default per-RPC timeout applied by the unary timeout interceptor.
//
// If unset or negative, a default timeout is applied (see [NewDialOptions] defaults).
//
// The interceptor always derives the outgoing context with this timeout. The
// effective deadline is the earlier of the parent context's deadline and the
// configured timeout; a later configured timeout cannot extend an earlier
// parent deadline. Streaming callers should use explicit context deadlines or
// a custom stream interceptor.
func WithClientTimeout(timeout time.Duration) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.timeout = timeout
	})
}

// WithClientKeepalive sets gRPC client keepalive ping and timeout parameters.
//
// Keepalive affects connection liveness detection and can help discover broken connections.
//
// If either value is unset (0), it defaults to the resolved client timeout (see [NewDialOptions]).
func WithClientKeepalive(ping, timeout time.Duration) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.keepalivePing = ping
		o.keepaliveTimeout = timeout
	})
}

// WithClientRetry enables retry behavior for unary client calls.
//
// Retries are applied via a unary client interceptor. The retry policy is derived from cfg and
// typically includes a maximum attempt count, per-retry timeout, and a backoff strategy.
// Optional policies decide whether a logical unary RPC is eligible for retry.
//
// When no policy is provided, only side-effect-safe unary RPCs are eligible for retry: AIP-style read methods,
// or calls carrying a request-id idempotency contract. Callers that need different behavior can pass an
// explicit policy.
//
// If cfg is nil, retries are not enabled.
func WithClientRetry(cfg *retry.Config, policies ...retry.Policy) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.retry = cfg
		o.retryPolicies = policies
	})
}

// WithClientBreaker enables circuit breaking for unary client calls from cfg.
//
// Circuit breakers are keyed per RPC full method name. Failure accounting is controlled by cfg.
// Streaming callers should use a custom stream interceptor for stream-specific breaker behavior.
func WithClientBreaker(cfg *breaker.Config) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.breaker = cfg
	})
}

// WithClientTLS enables TLS for the client connection using sec.
//
// TLS configuration is materialized when building dial options. A non-nil sec enables TLS, including an
// empty config that relies on system roots and the target host name. Source strings may be resolved via the
// package-registered filesystem (see the package [Register] function).
func WithClientTLS(sec *tls.Config) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.security = sec
	})
}

// WithClientDialOption configures raw gRPC dial options.
//
// This is an escape hatch for passing options not modeled by this package. NewDialOptions appends the
// provided options after the package's baseline options, so callers can override behavior when supported
// by gRPC.
//
// Pass all custom dial options for a client construction in one call. Repeating this option follows the
// package's last-wins functional option convention and replaces earlier raw dial options.
func WithClientDialOption(opts ...grpc.DialOption) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.opts = opts
	})
}

// WithClientUnaryInterceptors adds custom unary client interceptors after metadata propagation.
//
// Metadata propagation runs first so custom interceptors see the resolved user-agent and request-id.
// Interceptors provided here then run before the remaining standard interceptors added by this package
// (timeout, logging, retry, limiter, breaker, token injection, etc.).
//
// Pass all custom unary interceptors for a client construction in one call. Repeating this option follows
// the package's last-wins functional option convention and replaces earlier custom unary interceptors.
func WithClientUnaryInterceptors(unary ...grpc.UnaryClientInterceptor) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.unary = unary
	})
}

// WithClientStreamInterceptors adds custom stream client interceptors after metadata propagation.
//
// Metadata propagation runs first so custom interceptors see the resolved user-agent and request-id.
// Interceptors provided here then run before the remaining standard interceptors added by this package
// (logging, limiter, token injection, etc.).
//
// Pass all custom stream interceptors for a client construction in one call. Repeating this option follows
// the package's last-wins functional option convention and replaces earlier custom stream interceptors.
func WithClientStreamInterceptors(stream ...grpc.StreamClientInterceptor) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.stream = stream
	})
}

// WithClientLogger enables gRPC client logging interceptors.
//
// When configured, both unary and stream client interceptors may emit logs about RPC outcomes.
func WithClientLogger(logger *logger.Logger) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.logger = logger
	})
}

// WithClientUserAgent sets the user agent string used for the gRPC connection and metadata propagation.
//
// The value is used in two places:
//   - as the gRPC dial user agent ([grpc.WithUserAgent])
//   - for metadata propagation via the [github.com/alexfalkowski/go-service/v3/net/grpc/meta] interceptors
func WithClientUserAgent(userAgent env.UserAgent) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.userAgent = userAgent
	})
}

// WithClientID sets the request id generator used by metadata propagation interceptors.
//
// The generator is used to create a request id when one is not already present on the outgoing context
// or outgoing metadata.
func WithClientID(generator id.Generator) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.generator = generator
	})
}

// WithClientLimiter enables client-side rate limiting interceptors.
//
// When configured, unary client calls are rate-limited before being sent. Client streams are rate-limited
// when opened and while sending or receiving messages. If limiter is nil, rate limiting is not enabled.
func WithClientLimiter(limiter *limiter.Client) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.limiter = limiter
	})
}

func options(opts ...ClientOption) *clientOptions {
	resolved := &clientOptions{}
	for _, o := range opts {
		o.apply(resolved)
	}

	if resolved.timeout <= 0 {
		resolved.timeout = time.DefaultTimeout
	}

	if resolved.generator == nil {
		resolved.generator = uuid.NewGenerator()
	}

	return resolved
}
