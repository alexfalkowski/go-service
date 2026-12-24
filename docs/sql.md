# 🐘 SQL (Postgres)

[← Back to README](../README.md)

Configure PostgreSQL under `sql.pg`. Both `module.Server` and `module.Client` open the configured pools and close them on shutdown. Omit `sql.pg` to disable PostgreSQL. When disabled, the injected `*sql.DBs` is nil.

Supply at least one reader or writer DSN. Each pool has its own `dsns` and `settings`. Set positive values for `max_open_conns` and `max_idle_conns`, with `max_idle_conns` at most `max_open_conns`. Use [source strings](../README.md#-source-strings-secrets-dsns-paths) for credentials. If you are upgrading an existing configuration, rename `url` to `source` in each DSN entry.

Request `*sql.DBs` from `github.com/alexfalkowski/go-service/v3/database/sql` in your repository constructor. Use `Reader()` or `Writer()` to select a pool and handle the returned error. Opening a pool does not check connectivity. To verify readiness, register a [database health check](health.md) or call `Ping`, `PingReader` or `PingWriter` with a deadline.

Pass the request context to `QueryContext`, `ExecContext` and `BeginTx` to include database calls in the [operation summary](telemetry.md#operation-logs). Enable metrics to collect pool statistics. Traces can include the SQL statement in `db.query.text`. Use query parameters to keep sensitive values out of the statement text.

Example (with source strings for DSNs):

```yaml
sql:
  pg:
    reader:
      dsns:
        - source: env:PG_READER_DSN
      settings:
        max_open_conns: 20
        max_idle_conns: 10
        conn_max_idle_time: 30m
        conn_max_lifetime: 1h
    writer:
      dsns:
        - source: env:PG_WRITER_DSN
      settings:
        max_open_conns: 3
        max_idle_conns: 2
        conn_max_idle_time: 10m
        conn_max_lifetime: 30m
```

A literal DSN can use a PostgreSQL URL or a keyword/value connection string.

```yaml
sql:
  pg:
    writer:
      dsns:
        - source: host=localhost dbname=example
      settings:
        max_open_conns: 10
        max_idle_conns: 5
```

## Dependencies

![Dependencies](../assets/database.png)
