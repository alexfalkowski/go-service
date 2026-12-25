package http

import (
	tls "github.com/alexfalkowski/go-service/v4/crypto/tls/config"
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/id"
	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http/breaker"
	"github.com/alexfalkowski/go-service/v4/transport/http/limiter"
	"github.com/alexfalkowski/go-service/v4/transport/http/retry"
	"github.com/alexfalkowski/go-service/v4/transport/http/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/transport/http/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// ClientOption configures HTTP client construction.
//
// Client options are applied when assembling the client's [http.RoundTripper] stack (see [NewRoundTripper])
// and configuring the timeout, redirect policy and lifecycle of [NewClient].
//
// Most options are orthogonal and can be combined. Some options enable behavior by providing a non-nil
// dependency (for example, retries are enabled when [WithClientRetry] provides a non-nil config).
type ClientOption interface {
	apply(opts *clientOptions)
}

type clientOptions struct {
	gen           token.Generator
	generator     id.Generator
	roundTripper  http.RoundTripper
	redirect      func(*http.Request, []*http.Request) error
	lifecycle     signal.Lifecycle
	tls           *tls.Config
	fs            *os.FS
	retry         *retry.Config
	limiter       *limiter.Client
	logger        *logger.Logger
	breaker       *breaker.Config
	userAgent     env.UserAgent
	id            env.UserID
	retryPolicies []retry.Policy
	timeout       time.Duration
	compression   bool
}

type clientOptionFunc func(*clientOptions)

func (f clientOptionFunc) apply(o *clientOptions) {
	f(o)
}

// WithClientCompression enables gzip compression for HTTP client requests.
//
// When enabled, the composed RoundTripper will advertise support for gzip and transparently decompress
// gzipped responses when the server sends them.
//
// This option uses [github.com/alexfalkowski/go-service/v4/net/http/compress] and wraps the underlying transport.
func WithClientCompression() ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.compression = true
	})
}

// WithClientTokenGenerator enables token injection using gen and id.
//
// The client sets a Bearer Authorization header for each request. JWT and PASETO
// use the configured user id as the subject and the method plus URL path
// (for example `DELETE /users/123`) as the audience, excluding query parameters.
// Opaque clients read a provisioned bearer.
//
// Token-enabled clients use [http.SameOriginRedirect] so credentials are not forwarded to cross-origin
// redirect targets. Cross-origin redirects are returned to the caller as [http.ErrUseLastResponse].
func WithClientTokenGenerator(id env.UserID, gen token.Generator) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.id = id
		o.gen = gen
	})
}

// WithClientTimeout sets the [http.Client] timeout used by [NewClient].
//
// This is the overall time limit for requests made by the constructed client (including connection time,
// redirects, and reading the response body), as enforced by Go's [http.Client.Timeout] semantics.
//
// A non-positive timeout selects [time.DefaultTimeout].
func WithClientTimeout(timeout time.Duration) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.timeout = timeout
	})
}

// WithClientRedirect sets the redirect policy for [NewClient]. By default the
// client follows only same-origin redirects. Pass [http.IgnoreRedirect] to return
// redirects or nil to use Go's default policy. Token-enabled clients apply
// [http.SameOriginRedirect] before calling check.
func WithClientRedirect(check func(*http.Request, []*http.Request) error) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.redirect = check
	})
}

// WithClientLifecycle closes the base transport's idle connections when lc stops.
// It applies to clients constructed before lifecycle startup with [NewClient].
// A nil lifecycle disables registration. A custom transport supplied through
// [WithClientRoundTripper] participates when it implements CloseIdleConnections.
func WithClientLifecycle(lc signal.Lifecycle) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.lifecycle = lc
	})
}

// WithClientRoundTripper sets the base HTTP RoundTripper to wrap.
//
// This is an escape hatch for supplying a fully configured transport (for example, one with custom proxy,
// connection pooling, or test doubles).
//
// Supplying a round tripper bypasses TLS config construction and the call to [http.NewTransport].
func WithClientRoundTripper(rt http.RoundTripper) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.roundTripper = rt
	})
}

// WithClientRetry enables retry behavior for outbound HTTP requests.
//
// When configured, the composed RoundTripper will retry failed requests according to cfg (attempt count,
// backoff, and which status codes are considered retryable). Optional policies decide whether a logical
// request is eligible for retry.
//
// When no policy is provided, only side-effect-safe requests are eligible for retry: safe HTTP methods, or
// requests carrying a request-id idempotency contract. Callers that need different behavior can pass an
// explicit policy.
//
// If cfg is nil, retries are not enabled.
func WithClientRetry(cfg *retry.Config, policies ...retry.Policy) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.retry = cfg
		o.retryPolicies = policies
	})
}

// WithClientBreaker enables circuit breaking for outbound HTTP requests from cfg.
//
// Circuit breakers are applied in a RoundTripper wrapper. Breaker instances are keyed per request
// (by method + host) so that failures are isolated by downstream destination.
// Failure classification is controlled by cfg.
func WithClientBreaker(cfg *breaker.Config) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.breaker = cfg
	})
}

// WithClientLogger enables HTTP client logging middleware.
//
// When configured, the composed RoundTripper logs request outcomes (duration and status classification).
func WithClientLogger(logger *logger.Logger) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.logger = logger
	})
}

// WithClientUserAgent sets the user agent value used for metadata injection.
//
// The value is injected into outbound requests by the metadata RoundTripper ([github.com/alexfalkowski/go-service/v4/net/http/meta]).
func WithClientUserAgent(userAgent env.UserAgent) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.userAgent = userAgent
	})
}

// WithClientTLS enables TLS for the default HTTP transport selection.
//
// The default transport resolves TLS sources using [WithClientFS] or the filesystem
// supplied to [Register]. A custom transport supplied with [WithClientRoundTripper]
// handles its own TLS configuration.
func WithClientTLS(sec *tls.Config) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.tls = sec
	})
}

// WithClientFS supplies the filesystem for resolving TLS sources when constructing
// the default HTTP client transport. A nil filesystem uses the filesystem supplied
// to [Register]. A custom transport supplied with [WithClientRoundTripper] handles
// its own TLS configuration.
func WithClientFS(fs *os.FS) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.fs = fs
	})
}

// WithClientID sets the request id generator used by metadata injection middleware.
//
// The generator is used to create a request id when one is not already present on the outgoing context
// (as propagated by the meta package) and/or request headers.
func WithClientID(generator id.Generator) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.generator = generator
	})
}

// WithClientLimiter enables client-side rate limiting middleware.
//
// When configured, outbound requests are rate-limited before being sent. If limiter is nil, rate limiting
// is not enabled.
func WithClientLimiter(limiter *limiter.Client) ClientOption {
	return clientOptionFunc(func(o *clientOptions) {
		o.limiter = limiter
	})
}

func options(opts ...ClientOption) *clientOptions {
	resolved := &clientOptions{redirect: http.SameOriginRedirect}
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
