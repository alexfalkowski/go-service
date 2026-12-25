package telemetry_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/database/sql/driver"
	"github.com/alexfalkowski/go-service/v4/database/sql/pg"
	sqltelemetry "github.com/alexfalkowski/go-service/v4/database/sql/telemetry"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/telemetry"
	"github.com/alexfalkowski/go-service/v4/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"github.com/stretchr/testify/require"
)

func TestOpenReportsUnknownDriver(t *testing.T) {
	db, err := sqltelemetry.Open("missing", "dsn")
	require.Nil(t, db)
	require.Error(t, err)
	require.ErrorContains(t, err, `sql: unknown driver "missing"`)
}

func TestOpenRecordsQueryTextByDefault(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)
	driverName := test.RegisterBenchmarkSQLDriver(t, "test-sql-telemetry-")
	const query = "SELECT 'open-query'"

	db, err := sqltelemetry.Open(driverName, "benchmark")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	test.RequireSQLQueryRows(t, t.Context(), db, query)

	spans := exporter.Spans()
	requireSingleQuerySpan(t, spans)
	test.RequireSQLSpanQueryText(t, spans, query)
}

func TestRegisterPreservesInstrumentDriverOptions(t *testing.T) {
	const query = "SELECT 'instrumented-query'"

	for _, tc := range []struct {
		name           string
		opts           []sqltelemetry.Option
		checkQueryText func(testing.TB, []tracer.ReadOnlySpan, string)
	}{
		{name: "default", checkQueryText: test.RequireSQLSpanQueryText},
		{name: "query text disabled", opts: []sqltelemetry.Option{
			sqltelemetry.WithSpanOptions(sqltelemetry.SpanOptions{DisableQuery: true}),
		}, checkQueryText: test.RequireNoSQLSpanQueryText},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exporter := test.EnableIsolatedSpanExporter(t)
			d := sqltelemetry.InstrumentDriver(test.BenchmarkSQLDriver{}, tc.opts...)
			driverName := test.RegisterSQLDriver(t, "test-sql-telemetry-", d)
			db, err := sql.Open(driverName, "benchmark")
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, db.Close())
			})

			stmt, err := db.PrepareContext(telemetry.WithRequestExcluded(t.Context()), query)
			require.ErrorIs(t, err, driver.ErrSkip)
			require.Nil(t, stmt)
			require.Empty(t, exporter.Spans(), "excluded calls should skip SQL spans")

			test.RequireSQLQueryRows(t, t.Context(), db, query)

			spans := exporter.Spans()
			requireSingleQuerySpan(t, spans)
			tc.checkQueryText(t, spans, query)
		})
	}
}

func TestWithSpanOptionsCanDisableQueryText(t *testing.T) {
	test.ResetTelemetry(t)
	driverName := test.RegisterBenchmarkSQLDriver(t, "test-sql-telemetry-")
	exporter := test.EnableSpanExporter(t)
	const query = "SELECT 'omitted-query'"

	omitQuery := sqltelemetry.WithSpanOptions(sqltelemetry.SpanOptions{DisableQuery: true})
	db, err := sqltelemetry.Open(driverName, "benchmark", omitQuery)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	test.RequireSQLQueryRows(t, t.Context(), db, query)

	spans := exporter.Spans()
	require.NotEmpty(t, spans)
	test.RequireNoSQLSpanQueryText(t, spans, query)

	for _, tc := range []struct {
		name   string
		driver driver.Driver
		dsn    string
	}{
		{name: "legacy driver", driver: test.BenchmarkSQLDriver{}, dsn: "benchmark"},
		{name: "postgres driver", driver: pg.Driver(), dsn: "dbname=test"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registered := test.RegisterSQLDriver(t, "test-sql-telemetry-", tc.driver)
			db, err := sqltelemetry.Open(registered, tc.dsn, omitQuery)
			require.Nil(t, db)
			require.ErrorContains(t, err, "already instrumented")
		})
	}
}

func TestOpenAppliesSpanCallbacks(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)
	provider := tracer.GetProvider()
	tracer.SetProvider(tracer.NewNoopProvider())

	driverName := test.RegisterBenchmarkSQLDriver(t, "test-sql-telemetry-")
	operationKey := attributes.Key("test.span.operation")
	errorKey := attributes.Key("test.span.error")
	db, err := sqltelemetry.Open(driverName, "benchmark",
		sqltelemetry.WithTracerProvider(provider),
		sqltelemetry.WithSpanNameFormatter(func(_ context.Context, method sqltelemetry.Method, _ string) string {
			return "app." + string(method)
		}),
		sqltelemetry.WithAttributesGetter(func(_ context.Context, method sqltelemetry.Method, _ string, _ []driver.NamedValue) []attributes.KeyValue {
			return []attributes.KeyValue{operationKey.String(string(method))}
		}),
		sqltelemetry.WithSpanErrorAttributesGetter(func(err error) []attributes.KeyValue {
			return []attributes.KeyValue{errorKey.String(err.Error())}
		}),
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	const query = "SELECT 'prepared-query'"
	stmt, err := db.PrepareContext(telemetry.WithRequestExcluded(t.Context()), query)
	require.ErrorIs(t, err, driver.ErrSkip)
	require.Nil(t, stmt)

	stmt, err = db.PrepareContext(t.Context(), query)
	require.ErrorIs(t, err, driver.ErrSkip)
	require.Nil(t, stmt)

	spans := exporter.Spans()
	require.Len(t, spans, 1, "expected a span for the failed prepare")
	require.Equal(t, "app.sql.conn.prepare", spans[0].Name())
	require.Contains(t, spans[0].Attributes(), operationKey.String(string(sqltelemetry.MethodConnPrepare)))
	require.Contains(t, spans[0].Attributes(), errorKey.String(driver.ErrSkip.Error()))
	test.RequireSQLSpanQueryText(t, spans, query)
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
			db, err := sqltelemetry.Open(driverName, "benchmark",
				sqltelemetry.WithMeterProvider(provider),
				sqltelemetry.WithDisableSkipErrMeasurement(tt.disableSkipMeasurement),
				sqltelemetry.WithInstrumentAttributesGetter(func(_ context.Context, method sqltelemetry.Method, _ string, _ []driver.NamedValue) []attributes.KeyValue {
					return []attributes.KeyValue{operationKey.String(string(method))}
				}),
				sqltelemetry.WithInstrumentErrorAttributesGetter(func(err error) []attributes.KeyValue {
					return []attributes.KeyValue{errorKey.String(err.Error())}
				}),
			)
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, db.Close())
			})

			log, capture := test.NewCaptureLogger()
			ctx, job := log.Start(t.Context(), "prepare")
			stmt, err := db.PrepareContext(telemetry.WithRequestExcluded(ctx), "SELECT 1")
			require.ErrorIs(t, err, driver.ErrSkip)
			require.Nil(t, stmt)

			stmt, err = db.PrepareContext(ctx, "SELECT 1")
			require.ErrorIs(t, err, driver.ErrSkip)
			require.Nil(t, stmt)
			job.End()
			record := capture.RequireSingleRecord(t)
			require.NotContains(t, record.Attrs, "sql", "preparing a statement does not execute it")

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
			require.EqualValues(t, 1, point.Count, "only the included prepare contributes to duration")
			require.Subset(t, point.Attributes.ToSlice(), []attributes.KeyValue{
				operationKey.String(string(sqltelemetry.MethodConnPrepare)),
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

	registration, err := sqltelemetry.RegisterDBStatsMetrics(db, sqltelemetry.WithAttributes(attributes.DBSystemNamePostgreSQL))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, registration.Unregister())
	})

	test.RequireDBSystemName(t, reader, "postgresql")
}

func requireSingleQuerySpan(t *testing.T, spans []tracer.ReadOnlySpan) {
	t.Helper()

	var queries int
	for _, span := range spans {
		if span.Name() == string(sqltelemetry.MethodConnQuery) {
			queries++
		}
	}
	require.Equal(t, 1, queries, "a registered driver should record each query once")
}

func TestOperationCountsQueriesWithoutExporters(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	ctx, job := log.Start(t.Context(), "lookup")
	name := test.RegisterBenchmarkSQLDriver(t, "test-sql-operation-")
	db, err := sqltelemetry.Open(name, "benchmark",
		sqltelemetry.WithMeterProvider(metrics.NewNoopMeterProvider()),
		sqltelemetry.WithTracerProvider(tracer.NewNoopProvider()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	const query = "SELECT 'sensitive'"
	test.RequireSQLQueryRows(t, ctx, db, query)
	test.RequireSQLQueryRows(t, ctx, db, query)
	test.RequireSQLQueryRows(t, telemetry.WithRequestExcluded(ctx), db, query)
	job.End()
	sql := capture.RequireSingleRecord(t).Group("sql")
	require.Equal(t, int64(2), sql["queries"].Int64())
	require.Contains(t, sql, "duration")
	require.Len(t, sql, 2)
}

func TestOperationRecordsConnectionFailure(t *testing.T) {
	db, err := sqltelemetry.Open("pgx/v5", "host="+t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	log, capture := test.NewCaptureLogger()
	ctx, job := log.Start(test.WithUnsampledRemoteParent(t.Context()), "connect")
	_, err = db.QueryContext(ctx, "SELECT 1")
	require.Error(t, err)
	job.End()

	fields := capture.RequireSingleRecord(t).Group("sql")
	require.Equal(t, int64(1), fields["errors"].Int64())
	require.Len(t, fields, 1)
}
