package telemetry_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/database/sql/driver"
	"github.com/alexfalkowski/go-service/v3/database/sql/telemetry"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/stretchr/testify/require"
)

func TestOpenReportsUnknownDriver(t *testing.T) {
	db, err := telemetry.Open("missing", "dsn")
	require.Nil(t, db)
	require.Error(t, err)
	require.ErrorContains(t, err, `sql: unknown driver "missing"`)
}

func TestOpenDisablesRawQueryTextByDefault(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)

	driverName := test.RegisterBenchmarkSQLDriver(t, "test-sql-telemetry-")
	const query = "SELECT open-secret-query"

	db, err := telemetry.Open(driverName, "benchmark")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	test.RequireSQLQueryRows(t, db, query)

	spans := exporter.Spans()
	require.NotEmpty(t, spans)
	test.RequireNoSQLSpanQueryText(t, spans, query)
}

func TestWrapDriverDisablesRawQueryTextByDefault(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)

	driverName := test.RegisterSQLDriver(t, "test-sql-telemetry-", telemetry.WrapDriver(test.BenchmarkSQLDriver{}))
	const query = "SELECT wrap-secret-query"

	db, err := sql.Open(driverName, "benchmark")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	test.RequireSQLQueryRows(t, db, query)

	spans := exporter.Spans()
	require.NotEmpty(t, spans)
	test.RequireNoSQLSpanQueryText(t, spans, query)
}

func TestWithSpanOptionsCanEnableRawQueryText(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)

	driverName := test.RegisterBenchmarkSQLDriver(t, "test-sql-telemetry-")
	const query = "SELECT opt-in-query"

	db, err := telemetry.Open(driverName, "benchmark", telemetry.WithSpanOptions(telemetry.SpanOptions{}))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	test.RequireSQLQueryRows(t, db, query)

	spans := exporter.Spans()
	require.NotEmpty(t, spans)
	test.RequireSQLSpanQueryText(t, spans, query)
}

func TestOpenAppliesSpanCallbacks(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)
	provider := tracer.GetProvider()
	tracer.SetProvider(tracer.NewNoopProvider())

	driverName := test.RegisterBenchmarkSQLDriver(t, "test-sql-telemetry-")
	operationKey := attributes.Key("test.span.operation")
	errorKey := attributes.Key("test.span.error")
	db, err := telemetry.Open(driverName, "benchmark",
		telemetry.WithTracerProvider(provider),
		telemetry.WithSpanNameFormatter(func(_ context.Context, method telemetry.Method, _ string) string {
			return "app." + string(method)
		}),
		telemetry.WithAttributesGetter(func(_ context.Context, method telemetry.Method, _ string, _ []driver.NamedValue) []attributes.KeyValue {
			return []attributes.KeyValue{operationKey.String(string(method))}
		}),
		telemetry.WithSpanErrorAttributesGetter(func(err error) []attributes.KeyValue {
			return []attributes.KeyValue{errorKey.String(err.Error())}
		}),
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	const query = "SELECT prepare-secret-query"
	stmt, err := db.PrepareContext(t.Context(), query)
	require.ErrorIs(t, err, driver.ErrSkip)
	require.Nil(t, stmt)

	spans := exporter.Spans()
	require.Len(t, spans, 1, "expected a span for the failed prepare")
	require.Equal(t, "app.sql.conn.prepare", spans[0].Name())
	require.Contains(t, spans[0].Attributes(), operationKey.String(string(telemetry.MethodConnPrepare)))
	require.Contains(t, spans[0].Attributes(), errorKey.String(driver.ErrSkip.Error()))
	test.RequireNoSQLSpanQueryText(t, spans, query)
}

func TestOpenAppliesMeasurementOptions(t *testing.T) {
	tests := []struct {
		name                   string
		disableSkipMeasurement bool
	}{
		{name: "records ErrSkip as an error"},
		{name: "suppresses ErrSkip classification", disableSkipMeasurement: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := test.EnableMetricsReader(t)
			provider := metrics.GetMeterProvider()
			metrics.SetMeterProvider(metrics.NewNoopMeterProvider())

			driverName := test.RegisterBenchmarkSQLDriver(t, "test-sql-telemetry-")
			operationKey := attributes.Key("test.metric.operation")
			errorKey := attributes.Key("test.metric.error")
			db, err := telemetry.Open(driverName, "benchmark",
				telemetry.WithMeterProvider(provider),
				telemetry.WithDisableSkipErrMeasurement(tt.disableSkipMeasurement),
				telemetry.WithInstrumentAttributesGetter(func(_ context.Context, method telemetry.Method, _ string, _ []driver.NamedValue) []attributes.KeyValue {
					return []attributes.KeyValue{operationKey.String(string(method))}
				}),
				telemetry.WithInstrumentErrorAttributesGetter(func(err error) []attributes.KeyValue {
					return []attributes.KeyValue{errorKey.String(err.Error())}
				}),
			)
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, db.Close())
			})

			stmt, err := db.PrepareContext(t.Context(), "SELECT 1")
			require.ErrorIs(t, err, driver.ErrSkip)
			require.Nil(t, stmt)

			var result metrics.ResourceMetrics
			require.NoError(t, reader.Collect(t.Context(), &result))
			require.Len(t, result.ScopeMetrics, 1, "expected SQL instrumentation scope")
			measurements := result.ScopeMetrics[0].Metrics
			require.Len(t, measurements, 1, "expected the SQL operation duration metric")
			require.Equal(t, "db.client.operation.duration", measurements[0].Name)
			duration, ok := measurements[0].Data.(metrics.Histogram[float64])
			require.True(t, ok, "operation duration should be a histogram")
			require.Len(t, duration.DataPoints, 1, "expected a duration for the failed prepare")
			point := duration.DataPoints[0]
			require.Subset(t, point.Attributes.ToSlice(), []attributes.KeyValue{
				operationKey.String(string(telemetry.MethodConnPrepare)),
				errorKey.String(driver.ErrSkip.Error()),
			})
			require.Equal(t, !tt.disableSkipMeasurement, point.Attributes.HasValue("error.type"), "ErrSkip classification")
		})
	}
}

func TestRegisterDBStatsMetricsExportsAttributes(t *testing.T) {
	reader := test.EnableMetricsReader(t)
	driverName := test.RegisterBenchmarkSQLDriver(t, "test-sql-telemetry-")
	db, err := sql.Open(driverName, "benchmark")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	registration, err := telemetry.RegisterDBStatsMetrics(db, telemetry.WithAttributes(attributes.DBSystemNamePostgreSQL))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, registration.Unregister())
	})

	test.RequireDBSystemName(t, reader, "postgresql")
}
