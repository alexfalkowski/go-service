package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// NewRequestTracerProvider wraps provider so excluded requests preserve their
// parent span context while creating no recording span.
func NewRequestTracerProvider(provider trace.TracerProvider) trace.TracerProvider {
	return requestTracerProvider{TracerProvider: provider}
}

type requestTracerProvider struct{ trace.TracerProvider }

func (p requestTracerProvider) Tracer(name string, opts ...trace.TracerOption) trace.Tracer {
	return requestTracer{Tracer: p.TracerProvider.Tracer(name, opts...)}
}

type requestTracer struct{ trace.Tracer }

func (t requestTracer) Start(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	if telemetry.IsRequestExcluded(ctx) {
		return noop.Tracer{}.Start(ctx, name, opts...)
	}
	return t.Tracer.Start(ctx, name, opts...) //nolint:spancheck // The caller owns the returned span.
}
