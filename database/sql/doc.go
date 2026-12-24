// Package sql provides database connection pools for services and client commands.
//
// Configure PostgreSQL under sql.pg and request *[DBs] in your constructor. If PostgreSQL is disabled, the injected value is nil.
// The framework configures pool limits and closes the pools on shutdown.
//
// Use [DBs.Reader] for reads and [DBs.Writer] for writes. If no reader is configured, reads use a writer.
// Opening a pool does not verify connectivity. Use [DBs.Ping] with a deadline or register a database health check.
//
// Pass the request context to QueryContext, ExecContext and BeginTx so database calls contribute to the operation summary.
// When metrics are enabled, the service also reports connection pool statistics.
//
// The package re-exports standard [database/sql] types including [DB], [Tx], [TxOptions], [Stmt], [Null] and [ErrNoRows].
package sql
