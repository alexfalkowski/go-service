package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/internal/telemetry/operation"
	"github.com/alexfalkowski/go-service/v3/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/time"
)

type operationMeterProvider struct {
	metrics.MeterProvider
}

// Meter retains the supplied provider's instrumentation scope and options.
func (p operationMeterProvider) Meter(name string, opts ...metrics.MeterOption) metrics.Meter {
	return operationMeter{Meter: p.MeterProvider.Meter(name, opts...)}
}

type operationMeter struct {
	metrics.Meter
}

// Float64Histogram adds operation logging only to the SQL duration instrument.
func (m operationMeter) Float64Histogram(name string, opts ...metrics.Float64HistogramOption) (metrics.Float64Histogram, error) {
	histogram, err := m.Meter.Float64Histogram(name, opts...)
	if err != nil || name != attributes.DBClientOperationDurationName() {
		return histogram, err
	}

	return operationHistogram{Float64Histogram: histogram}, nil
}

type operationHistogram struct {
	metrics.Float64Histogram
}

// Enabled lets otelsql report durations when only the operation log needs them.
func (h operationHistogram) Enabled(ctx context.Context) bool {
	return h.Float64Histogram.Enabled(ctx) || operation.FromContext(ctx) != nil
}

// Record contributes to the operation log and forwards enabled measurements.
func (h operationHistogram) Record(ctx context.Context, seconds float64, opts ...metrics.RecordOption) {
	if event := operation.FromContext(ctx); event != nil {
		recordOperation(event, seconds, metrics.RecordAttributes(opts...))
		if !h.Float64Histogram.Enabled(ctx) {
			return
		}
	}

	h.Float64Histogram.Record(ctx, seconds, opts...)
}

// Connection setup and row lifetime contribute errors only.
func recordOperation(event *operation.Event, seconds float64, attrs attributes.Set) {
	method, _ := attrs.Value(attributes.DBOperationNameKey)
	failed := attrs.HasValue(attributes.ErrorTypeKey)

	var counter string
	switch Method(method.AsString()) {
	case MethodConnectorConnect, MethodRows:
		if failed {
			event.RecordFailure("sql")
		}
		return
	case MethodConnQuery, MethodStmtQuery:
		counter = "queries"
	case MethodConnExec, MethodStmtExec:
		counter = "executions"
	case MethodConnBeginTx:
		counter = "transactions"
	case MethodTxCommit:
		counter = "commits"
	case MethodTxRollback:
		counter = "rollbacks"
	default:
		return
	}

	elapsed := time.Duration(seconds * float64(time.Second))
	event.Observe("sql."+counter, elapsed, failed)
}
