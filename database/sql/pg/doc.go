// Package pg provides PostgreSQL support through the pgx database/sql driver.
//
// Configure at least one DSN under sql.pg.writer.dsns or sql.pg.reader.dsns. Set each source to a reference such as env:PG_WRITER_DSN.
// Include TLS options such as sslmode in the DSN. The framework passes them through to pgx unchanged.
//
// Request *[github.com/alexfalkowski/go-service/v4/database/sql.DBs] in your repository constructor. Both standard bundles manage pool settings, instrumentation and shutdown.
// Opening a pool does not verify connectivity. Use a bounded Ping or register a [github.com/alexfalkowski/go-service/v4/health/checker.NewDBChecker] for readiness.
package pg
