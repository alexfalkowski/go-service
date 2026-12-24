package http

import (
	"github.com/alexfalkowski/go-service/v3/config/client"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/compress"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/transport/http/breaker"
	"github.com/alexfalkowski/go-service/v3/transport/http/limiter"
	"github.com/alexfalkowski/go-service/v3/transport/http/retry"
	"github.com/alexfalkowski/go-service/v3/transport/http/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/transport/http/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// NewRoundTripper constructs an [http.RoundTripper] by composing middleware derived from opts.
//
// Defaults (see `options()`):
//   - timeout: 30s (used by [NewClient], not by the transport itself)
//   - request-id generator: uuid
//
// Base transport selection:
// If no base round tripper is configured (via [WithClientRoundTripper]), a transport is selected based on TLS:
//   - if TLS is disabled: the default HTTP transport is used (`http.NewTransport(nil)`)
//   - if TLS is enabled: TLS config is constructed using the filesystem supplied with [WithClientFS],
//     falling back to the registered filesystem (see [Register]), and passed to [http.NewTransport].
//
// Composition:
// Middleware is applied by wrapping the base RoundTripper. The order in which wrappers are applied matters.
// Given the implementation below, the resulting call stack (outermost → innermost) is:
//
//   - meta injection (User-Agent, Request-Id)
//   - logger (optional)
//   - retry (optional)
//   - limiter (optional)
//   - breaker (optional)
//   - token injection (optional)
//   - compression (optional)
//   - base transport
//
// Notes:
//   - [WithClientRoundTripper] short-circuits base transport selection and TLS config construction.
//   - Token injection remains inside retry so a fresh token is generated for each retry attempt.
//   - Retry wraps limiter and breaker so each retry attempt consumes quota and breaker capacity.
//   - The limiter stays outside the breaker so local quota denials are not counted as upstream failures.
func NewRoundTripper(opts ...ClientOption) (http.RoundTripper, error) {
	options := options(opts...)

	base, err := roundTripper(options)
	if err != nil {
		return nil, err
	}

	return applyClientMiddleware(base, options), nil
}

// NewClient constructs a new [http.Client].
//
// The returned client:
//   - uses the middleware stack described by [NewRoundTripper], and
//   - applies the configured client timeout (see [WithClientTimeout]).
//
// The default [http.SameOriginRedirect] policy returns cross-origin redirects
// to the caller. Configure other policies with [WithClientRedirect].
//
// Note: [http.NewClient] wraps the provided transport with OpenTelemetry instrumentation when tracing
// or metrics are enabled.
func NewClient(opts ...ClientOption) (*http.Client, error) {
	options := options(opts...)

	rt, err := roundTripper(options)
	if err != nil {
		return nil, err
	}

	client := http.NewClient(applyClientMiddleware(rt, options), options.timeout)
	client.CheckRedirect = options.redirect
	if options.gen != nil {
		check := client.CheckRedirect
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if err := http.SameOriginRedirect(req, via); err != nil || check == nil {
				return err
			}
			return check(req, via)
		}
	}

	if options.lifecycle == nil {
		return client, nil
	}

	// Like http.Client.CloseIdleConnections, check for the optional method.
	// Check the underlying transport directly because middleware can hide it.
	pool, ok := rt.(interface{ CloseIdleConnections() })
	if ok {
		options.lifecycle.Append(signal.Hook{
			OnStop: func(context.Context) error {
				pool.CloseIdleConnections()
				return nil
			},
		})
	}

	return client, nil
}

func applyClientMiddleware(ht http.RoundTripper, resolved *clientOptions) http.RoundTripper {
	if resolved.compression {
		ht = compress.Transport(ht)
	}

	if resolved.gen != nil {
		ht = token.NewRoundTripper(resolved.id, resolved.gen, ht)
	}

	if resolved.breaker != nil {
		ht = breaker.NewRoundTripper(ht, resolved.breaker.Options()...)
	}

	if resolved.limiter != nil {
		ht = limiter.NewRoundTripper(resolved.limiter, ht)
	}

	if resolved.retry != nil {
		ht = retry.NewRoundTripper(resolved.retry, ht, resolved.retryPolicies...)
	}

	if resolved.logger != nil {
		ht = logger.NewRoundTripper(resolved.logger, ht)
	}

	return meta.NewRoundTripper(resolved.userAgent, resolved.generator, ht)
}

func roundTripper(resolved *clientOptions) (http.RoundTripper, error) {
	ht := resolved.roundTripper
	if ht != nil {
		return ht, nil
	}

	if !resolved.tls.IsEnabled() {
		return http.NewTransport(nil), nil
	}

	clientFS := resolved.fs
	if clientFS == nil {
		clientFS = fs
	}

	conf, err := client.NewConfig(clientFS, resolved.tls)
	if err != nil {
		return nil, err
	}

	return http.NewTransport(conf), nil
}
