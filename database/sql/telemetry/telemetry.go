package telemetry

import (
	"database/sql"
	"database/sql/driver"

	"github.com/XSAM/otelsql"
	"github.com/alexfalkowski/go-service/v3/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
)

// Option is an alias of [otelsql.Option].
//
// It configures SQL OpenTelemetry instrumentation behavior such as emitted
// attributes and metric/tracing options.
type Option = otelsql.Option

// SpanOptions is an alias of [otelsql.SpanOptions].
//
// It configures SQL tracing span behavior.
type SpanOptions = otelsql.SpanOptions

// Method is an alias of [otelsql.Method], the operation passed to SQL telemetry callbacks.
type Method = otelsql.Method

// Event is an alias of [otelsql.Event], an event recorded during a SQL operation.
type Event = otelsql.Event

// MethodConnectorConnect re-exports [otelsql.MethodConnectorConnect].
const MethodConnectorConnect = otelsql.MethodConnectorConnect

// MethodConnPing re-exports [otelsql.MethodConnPing].
const MethodConnPing = otelsql.MethodConnPing

// MethodConnExec re-exports [otelsql.MethodConnExec].
const MethodConnExec = otelsql.MethodConnExec

// MethodConnQuery re-exports [otelsql.MethodConnQuery].
const MethodConnQuery = otelsql.MethodConnQuery

// MethodConnPrepare re-exports [otelsql.MethodConnPrepare].
const MethodConnPrepare = otelsql.MethodConnPrepare

// MethodConnBeginTx re-exports [otelsql.MethodConnBeginTx].
const MethodConnBeginTx = otelsql.MethodConnBeginTx

// MethodConnResetSession re-exports [otelsql.MethodConnResetSession].
const MethodConnResetSession = otelsql.MethodConnResetSession

// MethodTxCommit re-exports [otelsql.MethodTxCommit].
const MethodTxCommit = otelsql.MethodTxCommit

// MethodTxRollback re-exports [otelsql.MethodTxRollback].
const MethodTxRollback = otelsql.MethodTxRollback

// MethodStmtExec re-exports [otelsql.MethodStmtExec].
const MethodStmtExec = otelsql.MethodStmtExec

// MethodStmtQuery re-exports [otelsql.MethodStmtQuery].
const MethodStmtQuery = otelsql.MethodStmtQuery

// MethodRows re-exports [otelsql.MethodRows].
const MethodRows = otelsql.MethodRows

// EventRowsNext re-exports [otelsql.EventRowsNext].
const EventRowsNext = otelsql.EventRowsNext

// SpanFilter is an alias of [otelsql.SpanFilter], used by [SpanOptions].
type SpanFilter = otelsql.SpanFilter

// SpanNameFormatter is an alias of [otelsql.SpanNameFormatter].
type SpanNameFormatter = otelsql.SpanNameFormatter

// AttributesGetter is an alias of [otelsql.AttributesGetter].
type AttributesGetter = otelsql.AttributesGetter

// SpanErrorAttributesGetter is an alias of [otelsql.SpanErrorAttributesGetter].
type SpanErrorAttributesGetter = otelsql.SpanErrorAttributesGetter

// InstrumentAttributesGetter is an alias of [otelsql.InstrumentAttributesGetter].
type InstrumentAttributesGetter = otelsql.InstrumentAttributesGetter

// InstrumentErrorAttributesGetter is an alias of [otelsql.InstrumentErrorAttributesGetter].
type InstrumentErrorAttributesGetter = otelsql.InstrumentErrorAttributesGetter

// Open opens a [database/sql.DB] handle with OpenTelemetry instrumentation.
//
// Raw SQL query text capture is disabled by default. Callers that need raw
// statements in spans may opt in with [WithSpanOptions].
func Open(driverName, dataSourceName string, opts ...Option) (*sql.DB, error) {
	return otelsql.Open(driverName, dataSourceName, optionsWithDefaults(opts)...)
}

// WrapDriver wraps a [database/sql/driver.Driver] with OpenTelemetry
// instrumentation.
//
// Raw SQL query text capture is disabled by default. Callers that need raw
// statements in spans may opt in with [WithSpanOptions].
func WrapDriver(driver driver.Driver, opts ...Option) driver.Driver {
	return otelsql.WrapDriver(driver, optionsWithDefaults(opts)...)
}

// WithAttributes adds static attributes to SQL telemetry spans and metrics.
//
// This is a thin wrapper around [otelsql.WithAttributes].
func WithAttributes(attrs ...attributes.KeyValue) Option {
	return otelsql.WithAttributes(attrs...)
}

// WithSpanOptions configures SQL tracing span behavior.
//
// This is a thin wrapper around [otelsql.WithSpanOptions].
func WithSpanOptions(opts SpanOptions) Option {
	return otelsql.WithSpanOptions(opts)
}

// WithSpanNameFormatter sets how SQL span names are generated via [otelsql.WithSpanNameFormatter].
func WithSpanNameFormatter(formatter SpanNameFormatter) Option {
	return otelsql.WithSpanNameFormatter(formatter)
}

// WithAttributesGetter adds attributes when a SQL span starts via [otelsql.WithAttributesGetter].
func WithAttributesGetter(getter AttributesGetter) Option {
	return otelsql.WithAttributesGetter(getter)
}

// WithSpanErrorAttributesGetter adds attributes to a recording SQL span when an operation returns an error.
// See [otelsql.WithSpanErrorAttributesGetter] for how the callback interacts with span error recording.
func WithSpanErrorAttributesGetter(getter SpanErrorAttributesGetter) Option {
	return otelsql.WithSpanErrorAttributesGetter(getter)
}

// WithInstrumentAttributesGetter adds attributes to SQL operation measurements via [otelsql.WithInstrumentAttributesGetter].
func WithInstrumentAttributesGetter(getter InstrumentAttributesGetter) Option {
	return otelsql.WithInstrumentAttributesGetter(getter)
}

// WithInstrumentErrorAttributesGetter adds error attributes to SQL operation measurements via [otelsql.WithInstrumentErrorAttributesGetter].
func WithInstrumentErrorAttributesGetter(getter InstrumentErrorAttributesGetter) Option {
	return otelsql.WithInstrumentErrorAttributesGetter(getter)
}

// WithDisableSkipErrMeasurement controls whether metrics treat [driver.ErrSkip] as an error.
// See [otelsql.WithDisableSkipErrMeasurement].
func WithDisableSkipErrMeasurement(disable bool) Option {
	return otelsql.WithDisableSkipErrMeasurement(disable)
}

// WithTracerProvider sets the provider for SQL spans via [otelsql.WithTracerProvider].
func WithTracerProvider(provider tracer.Provider) Option {
	return otelsql.WithTracerProvider(provider)
}

// WithMeterProvider sets the provider for SQL metrics via [otelsql.WithMeterProvider].
func WithMeterProvider(provider metrics.MeterProvider) Option {
	return otelsql.WithMeterProvider(provider)
}

// RegisterDBStatsMetrics registers OpenTelemetry DB stats metrics for db.
//
// This is a thin wrapper around [otelsql.RegisterDBStatsMetrics].
func RegisterDBStatsMetrics(db *sql.DB, opts ...Option) (metrics.Registration, error) {
	return otelsql.RegisterDBStatsMetrics(db, opts...)
}

func optionsWithDefaults(opts []Option) []Option {
	options := make([]Option, 0, len(opts)+1)
	options = append(options, WithSpanOptions(SpanOptions{DisableQuery: true}))
	options = append(options, opts...)

	return options
}
