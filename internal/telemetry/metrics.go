package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
)

// NewRequestMeterProvider wraps provider so synchronous float64 histograms skip excluded requests.
// Pool statistics and other instruments are delegated directly to provider.
func NewRequestMeterProvider(provider metrics.MeterProvider) metrics.MeterProvider {
	return requestMeterProvider{MeterProvider: provider}
}

type requestMeterProvider struct{ metrics.MeterProvider }

func (p requestMeterProvider) Meter(name string, opts ...metrics.MeterOption) metrics.Meter {
	return requestMeter{Meter: p.MeterProvider.Meter(name, opts...)}
}

type requestMeter struct{ metrics.Meter }

func (m requestMeter) Float64Histogram(name string, opts ...metrics.Float64HistogramOption) (metrics.Float64Histogram, error) {
	histogram, err := m.Meter.Float64Histogram(name, opts...)
	if err != nil {
		return nil, err
	}
	return requestHistogram{Float64Histogram: histogram}, nil
}

type requestHistogram struct{ metrics.Float64Histogram }

func (h requestHistogram) Enabled(ctx context.Context) bool {
	return !telemetry.IsRequestExcluded(ctx) && h.Float64Histogram.Enabled(ctx)
}

func (h requestHistogram) Record(ctx context.Context, value float64, opts ...metrics.RecordOption) {
	if !telemetry.IsRequestExcluded(ctx) {
		h.Float64Histogram.Record(ctx, value, opts...)
	}
}
