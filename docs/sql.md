# 🐘 SQL (Postgres)

[← Back to README](../README.md)

Configure PostgreSQL under `sql.pg`. Both `module.Server` and `module.Client` open the configured pools and close them on shutdown. Omit `sql.pg` to disable PostgreSQL. When disabled, the injected `*sql.DBs` is nil.

Supply at least one reader or writer DSN. Each pool has its own `dsns` and `settings`. Set positive values for `max_open_conns` and `max_idle_conns`, with `max_idle_conns` at most `max_open_conns`. Use [source strings](configuration.md#source-strings) for credentials. If you are upgrading an existing configuration, rename `url` to `source` in each DSN entry.

Request `*sql.DBs` from `github.com/alexfalkowski/go-service/v4/database/sql` in your repository constructor. Select a configured pool with `Reader()` or `Writer()` and handle any error. To keep traffic away from replicas that cannot reach PostgreSQL, register a [database readiness check](health.md#register-a-readiness-check). Opening a pool alone does not verify connectivity.

Pass the request context to `QueryContext`, `ExecContext` and `BeginTx` to include database calls in the [operation summary](telemetry.md#operation-logs). Enable metrics to collect pool statistics. Traces can include the SQL statement in `db.query.text`. Use query parameters to keep sensitive values out of the statement text.

Set `PG_READER_DSN` and `PG_WRITER_DSN` in your deployment. This configuration allows up to 20 open reader connections and 3 open writer connections per replica.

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

For local development without credentials, you can use a PostgreSQL URL or a keyword/value connection string. This example uses a single writer pool.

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
