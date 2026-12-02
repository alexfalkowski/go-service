package http

import (
	"net/http"
	"net/http/httptrace"

	"github.com/alexfalkowski/go-service/v3/context"
	httptelemetry "github.com/alexfalkowski/go-service/v3/net/http/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/time"
)

// ClosingRoundTripper adapts a function to RoundTripper while making request-body ownership explicit.
//
// The function's third return value reports whether ClosingRoundTripper should close req.Body before returning.
// Return true when the function rejects the request locally without delegating to another RoundTripper.
// Return false after delegating because the delegated RoundTripper owns the request body.
type ClosingRoundTripper func(req *Request) (*Response, error, bool)

// RoundTrip calls s and closes req.Body when s asks it to.
func (s ClosingRoundTripper) RoundTrip(req *Request) (*Response, error) {
	res, err, closeBody := s(req)
	if closeBody && req != nil && req.Body != nil && req.Body != NoBody {
		_ = req.Body.Close()
	}

	return res, err
}

// NewClient constructs an HTTP client with a request timeout.
//
// When tracing or metrics are enabled, the returned client wraps the provided RoundTripper with a telemetry
// transport. Client span names use the HTTP method and the destination URL unless an RPC method or
// route template takes precedence. When tracing is enabled, the transport uses the service's tracer
// provider and records HTTP network timings as child spans.
// Requests marked by [telemetry.WithRequestExcluded] skip client instrumentation while preserving propagation.
//
// The provided timeout is assigned to [http.Client.Timeout] (total time limit for requests, including
// connection time, redirects, and reading the response body).
func NewClient(rt http.RoundTripper, timeout time.Duration) *http.Client {
	var transport http.RoundTripper
	if metrics.IsEnabled() || tracer.IsEnabled() {
		options := []httptelemetry.Option{httptelemetry.WithSpanNameFormatter(httptelemetry.ClientSpanName)}
		if tracer.IsEnabled() {
			options = append(options, httptelemetry.WithTracerProvider(tracer.GetProvider()))
			options = append(options, httptelemetry.WithClientTrace(func(ctx context.Context) *httptrace.ClientTrace {
				return httptelemetry.NewClientTrace(ctx)
			}))
		}

		if rt == nil {
			rt = http.DefaultTransport
		}
		transport = clientTransport{
			rt:           rt,
			instrumented: httptelemetry.NewTransport(rt, options...),
			propagator:   telemetry.GetPropagator(),
		}
	} else {
		transport = rt
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout.Duration(),
	}
}

type clientTransport struct {
	rt           http.RoundTripper
	instrumented http.RoundTripper
	propagator   telemetry.TextMapPropagator
}

func (t clientTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	if !telemetry.IsRequestExcluded(ctx) {
		return t.instrumented.RoundTrip(req)
	}

	req = req.Clone(ctx)
	t.propagator.Inject(ctx, telemetry.HeaderCarrier(req.Header))
	return t.rt.RoundTrip(req)
}
