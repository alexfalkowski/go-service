package telemetry

import (
	"cmp"
	"net/http"
	"net/http/httptrace"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/net/http/internal/meta"
	"github.com/alexfalkowski/go-service/v4/net/url"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"go.opentelemetry.io/contrib/instrumentation/net/http/httptrace/otelhttptrace"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Option configures OpenTelemetry HTTP instrumentation.
type Option = otelhttp.Option

// WithTracerProvider selects the provider used to create HTTP spans.
func WithTracerProvider(provider tracer.Provider) Option {
	return otelhttp.WithTracerProvider(provider)
}

// WithSpanNameFormatter sets the name of each HTTP span using format.
// Server instrumentation can call format again after routing to include the matched pattern.
func WithSpanNameFormatter(format func(operation string, req *http.Request) string) Option {
	return otelhttp.WithSpanNameFormatter(format)
}

// ClientSpanName formats an outbound span name from the HTTP method and the RPC method, URL template,
// or destination URL, in that order. Redirects use their own destination URL. URL names include the
// query string and omit user information and fragments.
func ClientSpanName(_ string, req *http.Request) string {
	method := strings.ToUpper(cmp.Or(req.Method, http.MethodGet))
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
	default:
		method = "HTTP"
	}

	if req.Response == nil {
		ctx := req.Context()
		rpc := meta.RPCMethod(ctx)
		if _, _, ok := url.SplitPath(rpc); ok {
			return strings.Concat(method, strings.Space, rpc)
		}
		if template := meta.URLTemplate(ctx); !strings.IsEmpty(template) {
			return strings.Concat(method, strings.Space, template)
		}
	}

	if req.URL == nil {
		return method
	}
	target := url.URL{
		Scheme: req.URL.Scheme, Host: req.URL.Host, Path: req.URL.Path, RawPath: req.URL.RawPath,
		RawQuery: req.URL.RawQuery, ForceQuery: req.URL.ForceQuery,
	}
	return strings.Concat(method, strings.Space, target.String())
}

// NewClientTrace returns a [net/http/httptrace.ClientTrace] that is integrated with
// OpenTelemetry. It redacts X-CSRF-Token alongside the default sensitive headers.
//
// The returned trace can be attached to an outbound request context using
// [httptrace.WithClientTrace]. It observes HTTP client request lifecycle events
// (DNS start/done, connect start/done, TLS handshake, etc.) and records
// additional telemetry according to the provided options and the OpenTelemetry
// SDK configuration in your application.
//
// This function delegates to [otelhttptrace.NewClientTrace]. For exact semantics
// and supported [otelhttptrace.ClientTraceOption] values, consult the upstream
// otelhttptrace documentation for the version you vend.
func NewClientTrace(ctx context.Context, opts ...otelhttptrace.ClientTraceOption) *httptrace.ClientTrace {
	opts = append([]otelhttptrace.ClientTraceOption{otelhttptrace.WithRedactedHeaders("X-Csrf-Token")}, opts...)
	return otelhttptrace.NewClientTrace(ctx, opts...)
}

// WithClientTrace returns an [otelhttp.Option] that instructs an otelhttp
// instrumented transport to attach an [httptrace.ClientTrace] derived from a
// request context.
//
// This is typically used when constructing an instrumented transport (see
// NewTransport) so that each request can have an httptrace trace created from
// its context.
//
// This function delegates to [otelhttp.WithClientTrace]. For exact semantics and
// supported behavior, consult the upstream otelhttp documentation for the
// version you vend.
func WithClientTrace(f func(context.Context) *httptrace.ClientTrace) otelhttp.Option {
	return otelhttp.WithClientTrace(f)
}

// NewTransport returns an [http.RoundTripper] instrumented with OpenTelemetry.
//
// It wraps the provided transport (for example [http.DefaultTransport]) and
// produces client-side spans and/or metrics for outbound HTTP requests according
// to the provided options and the OpenTelemetry SDK configuration in your
// application.
//
// A nil rt uses [http.DefaultTransport].
//
// This function delegates to [otelhttp.NewTransport]. For exact semantics and
// supported [otelhttp.Option] values, consult the upstream otelhttp documentation
// for the version you vend.
func NewTransport(rt http.RoundTripper, opts ...Option) http.RoundTripper {
	return otelhttp.NewTransport(rt, opts...)
}

// NewHandler returns an [http.Handler] that is instrumented with OpenTelemetry.
//
// It wraps the provided handler and creates server-side spans and/or metrics for
// inbound HTTP requests according to the provided options and the OpenTelemetry
// SDK configuration in your application.
//
// The operation parameter is used by upstream otelhttp as the span name or a
// component of the span name (depending on the upstream version and options).
//
// This function delegates to [otelhttp.NewHandler]. For exact semantics and
// supported [otelhttp.Option] values, consult the upstream otelhttp documentation
// for the version you vend.
func NewHandler(handler http.Handler, operation string, opts ...otelhttp.Option) http.Handler {
	return otelhttp.NewHandler(handler, operation, opts...)
}
