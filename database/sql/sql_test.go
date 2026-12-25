package sql_test

import (
	"strconv"
	"testing"

	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/database/sql/driver"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/runtime"
	"github.com/alexfalkowski/go-sync"
	"github.com/stretchr/testify/require"
)

var sqlDriverID sync.Uint64

func TestModuleLogsTransactionsWithoutExporters(t *testing.T) {
	writer := test.NewPGWriterWithoutExporters(t)
	log, capture := test.NewCaptureLogger()
	ctx, job := log.Start(t.Context(), "transactions")

	successful, err := writer.BeginTx(ctx, nil)
	require.NoError(t, err)
	_, err = successful.ExecContext(ctx, "SELECT 1")
	require.NoError(t, err)
	require.NoError(t, successful.Commit())

	failed, err := writer.BeginTx(ctx, nil)
	require.NoError(t, err)
	_, err = failed.ExecContext(ctx, "SELECT 1 / 0")
	require.Error(t, err)
	require.NoError(t, failed.Rollback())

	job.End()
	fields := capture.RequireSingleRecord(t).Group("sql")
	require.Equal(t, int64(2), fields["transactions"].Int64())
	require.Equal(t, int64(2), fields["executions"].Int64())
	require.Equal(t, int64(1), fields["commits"].Int64())
	require.Equal(t, int64(1), fields["rollbacks"].Int64())
	require.Equal(t, int64(1), fields["errors"].Int64())
}

func TestOperationRecordsRowFailure(t *testing.T) {
	writer := test.NewPGWriterWithoutExporters(t)
	log, capture := test.NewCaptureLogger()
	ctx, job := log.Start(test.WithUnsampledRemoteParent(t.Context()), "read")

	rows, err := writer.QueryContext(ctx, "SELECT 1 / n FROM generate_series(1, 0, -1) AS n")
	require.NoError(t, err)
	defer rows.Close()
	require.True(t, rows.Next())
	require.False(t, rows.Next())
	require.Error(t, rows.Err())
	job.End()

	fields := capture.RequireSingleRecord(t).Group("sql")
	require.Equal(t, int64(1), fields["queries"].Int64())
	require.Equal(t, int64(1), fields["errors"].Int64())
}

func TestOpenUnknownDriver(t *testing.T) {
	db, err := sql.Open("go-service-missing-driver", "benchmark")

	require.Error(t, err)
	require.Nil(t, db)
}

func TestConfigIsEnabled(t *testing.T) {
	require.False(t, (*sql.Config)(nil).IsEnabled())
	require.True(t, (&sql.Config{}).IsEnabled())
}

func TestConvertAssignConvertsStringToInteger(t *testing.T) {
	var value int64

	require.NoError(t, sql.ConvertAssign(driver.ScanContext{}, &value, "42"))
	require.Equal(t, int64(42), value)

	require.Error(t, sql.ConvertAssign(driver.ScanContext{}, &value, "invalid"))
}

func TestNamedPreservesNameAndValue(t *testing.T) {
	require.Equal(t, sql.NamedArg{Name: "id", Value: 42}, sql.Named("id", 42))
}

func TestRegisterMakesDriverAvailable(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)
	name := t.Name() + strconv.FormatUint(sqlDriverID.Add(1), 10)
	require.NoError(t, sql.Register(name, test.BenchmarkSQLDriver{}))

	require.Contains(t, sql.Drivers(), name)

	db, err := sql.Open(name, "benchmark")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	test.RequireSQLQueryRows(t, t.Context(), db, "SELECT registered")
	require.NotEmpty(t, exporter.Spans())

	require.ErrorIs(t, sql.Register(name, test.BenchmarkSQLDriver{}), runtime.ErrRecovered)
}

func TestOpenWithConnector(t *testing.T) {
	db := sql.OpenDB(test.BenchmarkSQLConnector{})
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	test.RequireSQLQueryRows(t, t.Context(), db, "SELECT connector")
}
