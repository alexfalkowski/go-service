package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"go.opentelemetry.io/otel/metric"
)

// NewRequestMeterProvider wraps provider so synchronous float64 histograms skip excluded requests.
// Pool statistics and other instruments are delegated directly to provider.
func NewRequestMeterProvider(provider metric.MeterProvider) metric.MeterProvider {
	return requestMeterProvider{MeterProvider: provider}
}

type requestMeterProvider struct{ metric.MeterProvider }

func (p requestMeterProvider) Meter(name string, opts ...metric.MeterOption) metric.Meter {
	return requestMeter{Meter: p.MeterProvider.Meter(name, opts...)}
}

type requestMeter struct{ metric.Meter }

func (m requestMeter) Float64Histogram(name string, opts ...metric.Float64HistogramOption) (metric.Float64Histogram, error) {
	histogram, err := m.Meter.Float64Histogram(name, opts...)
	if err != nil {
		return nil, err
	}
	return requestHistogram{Float64Histogram: histogram}, nil
}

type requestHistogram struct{ metric.Float64Histogram }

func (h requestHistogram) Enabled(ctx context.Context) bool {
	return !telemetry.IsRequestExcluded(ctx) && h.Float64Histogram.Enabled(ctx)
}

func (h requestHistogram) Record(ctx context.Context, value float64, opts ...metric.RecordOption) {
	if !telemetry.IsRequestExcluded(ctx) {
		h.Float64Histogram.Record(ctx, value, opts...)
	}
}
