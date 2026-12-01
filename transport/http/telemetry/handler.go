package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/net/http"
	httptelemetry "github.com/alexfalkowski/go-service/v3/net/http/telemetry"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

// NewHandler wraps next with HTTP server instrumentation. Operation routes and
// requests matched by the optional filter skip server spans and request metrics.
// When instrumentation is enabled, excluded requests still extract incoming trace
// context and baggage. Their contexts carry the exclusion for downstream middleware.
// Supply the server's mux and route policy.
func NewHandler(next http.Handler, mux *http.ServeMux, policy *http.RoutePolicy, filter *telemetry.RequestFilter) http.Handler {
	instrumented := next
	var propagator propagation.TextMapPropagator
	if metrics.IsEnabled() || tracer.IsEnabled() {
		instrumented = httptelemetry.NewHandler(next, "http.server")
		propagator = otel.GetTextMapPropagator()
	}

	return http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		matched := *req
		if strings.IsEmpty(matched.Pattern) {
			_, matched.Pattern = mux.Handler(req)
		}

		ctx := req.Context()
		if policy.IsOperation(&matched) || filter.Excludes(telemetry.Request{Pattern: matched.Pattern}) {
			ctx = telemetry.WithRequestExcluded(ctx)
		}

		if telemetry.IsRequestExcluded(ctx) {
			if propagator != nil {
				ctx = propagator.Extract(ctx, propagation.HeaderCarrier(req.Header))
			}
			next.ServeHTTP(res, req.WithContext(ctx))
			return
		}

		instrumented.ServeHTTP(res, req)
	})
}
