package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
)

// NewRequestTracerProvider wraps provider so excluded requests preserve their
// parent span context while creating no recording span.
func NewRequestTracerProvider(provider tracer.Provider) tracer.Provider {
	return requestTracerProvider{Provider: provider}
}

type requestTracerProvider struct{ tracer.Provider }

func (p requestTracerProvider) Tracer(name string, opts ...tracer.TracerOption) tracer.Tracer {
	return requestTracer{Tracer: p.Provider.Tracer(name, opts...)}
}

type requestTracer struct{ tracer.Tracer }

func (t requestTracer) Start(ctx context.Context, name string, opts ...tracer.SpanStartOption) (context.Context, tracer.Span) {
	if telemetry.IsRequestExcluded(ctx) {
		return tracer.NoopTracer{}.Start(ctx, name, opts...)
	}
	return t.Tracer.Start(ctx, name, opts...) //nolint:spancheck // The caller owns the returned span.
}
