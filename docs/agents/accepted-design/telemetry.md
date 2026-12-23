# Accepted Design: Telemetry

These entries are part of the [accepted design index](../accepted-design.md)
and carry the same mandatory weight.

- `telemetry.RegisterPropagation(...)` installs the global OpenTelemetry
  propagator.
- Operation logs use the active OpenTelemetry trace sampling decision. The
  HTTP or gRPC server owns the summary, and a job or client call can own one
  outside a server request. Service code uses `telemetry/logger`. The shared
  collector lives in `internal/telemetry/operation`. Service code passes the Go
  error to `logger.Observe`. Integrations classify protocol-specific outcomes
  and choose their own field names. The collector aggregates repeated calls,
  tracks failures and applies sampling when the root finishes. There is no
  fixed key cap.
- A configured logger automatically enables HTTP and gRPC summaries. Each
  server request gets its own root through `Logger.StartServerOperation`.
  A client with `WithClientLogger` uses `Logger.StartClientOperation` to join
  its parent or start a standalone root. A gRPC stream reports its terminal
  status once. A standalone gRPC client without a parent trace uses the first
  attempt's span so retries keep one sampling decision for the logical call.
  Jobs use `Logger.Start`. Request exclusions apply to all three.
  SQL driver registration enables instrumentation for logging-only services too.
- `transport/retry/telemetry`, `transport/breaker/telemetry`,
  `transport/limiter/telemetry` and `cache/telemetry` each define their own
  `Observer` interface and `FromContext` lookup. HTTP and gRPC share the retry
  and breaker interfaces. Each package's `logObserver` translates outcomes
  into fields on the same operation event. Each package returns its own
  no-op when the request is excluded or has no operation.
- OTLP exporter endpoints intentionally come from explicit go-service config
  fields such as `telemetry.logger.endpoint`, `telemetry.metrics.endpoint`, and
  `telemetry.tracer.endpoint`. Standard OpenTelemetry endpoint environment variables
  such as `OTEL_EXPORTER_OTLP_ENDPOINT` are not fallback sources and should not
  be projected into config by default. Operators that want env-managed endpoints
  should set the go-service config values through their deployment/config
  source; do not flag missing automatic `OTEL_*` endpoint projection as a
  feature gap unless the documented support boundary changes.
- OTLP header maps are intentionally passed to the selected exporter after
  source resolution without repository-owned HTTP or gRPC syntax validation.
  Missing `env:` values and unreadable `file:` values still fail startup, but
  malformed administrator-supplied names or resolved values may be rejected by
  the exporter only when it attempts an export. Do not flag that upstream
  protocol rejection as a local code issue. Report only concrete local bugs such
  as valid headers being altered or dropped, explicit headers being ignored,
  secret values being exposed, or a public promise of local syntax validation.
- Prometheus pull metrics are intentionally exposed through the service HTTP
  transport at `/<name>/metrics` when HTTP transport and Prometheus metrics are
  enabled. Do not flag the absence of a Prometheus scrape endpoint on the debug
  server, or the absence of a built-in scrape endpoint for gRPC-only/non-HTTP
  services, as a feature, reliability, or operator gap. Services that want
  Prometheus pull metrics should enable the HTTP transport endpoint, expose a
  service-owned scrape route, or use OTLP push metrics. Report only concrete
  bugs such as the documented HTTP metrics route not being registered, ignored
  explicit metrics config, or a changed public support boundary.
- Telemetry logger, metrics, and tracer setup installs process-global
  OpenTelemetry providers. Do not flag provider globals leaking after DI startup
  failure solely because lifecycle `OnStop` does not run; supported service
  startup failure exits the process. Report only concrete same-process reuse bugs
  in supported tests/tools, ignored successful shutdown cleanup, or an API
  promise that failed startup is recoverable in the same process.
- Process-global telemetry logger state, including the OpenTelemetry logger
  provider and the process-wide `slog` default installed by the OTLP logger, is
  intentionally not reset during normal process shutdown. Do not flag stale
  logger/provider globals after a clean lifecycle stop solely because a
  hypothetical same-process app instance could be started after shutdown.
  Supported service shutdown exits the process; report only concrete reuse bugs
  in supported tests/tools that actually continue running after shutdown and
  require isolated global logger state.
- Telemetry logger, metrics, and tracer shutdown hooks intentionally ignore
  provider/exporter shutdown errors so one telemetry flush failure does not stop
  later lifecycle shutdown hooks. Do not flag swallowed telemetry shutdown
  export errors as reliability gaps solely because operators will not see those
  final flush failures; report only concrete bugs such as shutdown hooks not
  running, globals not resetting after successful shutdown, or a public API
  promise to surface telemetry shutdown errors.
- The effective log level is intentionally resolved once from
  `telemetry.logger.level` at startup and installed as the process-wide `slog`
  default; there is no runtime log-level mutation endpoint or `slog.LevelVar`
  toggle. The debug server is off by default and not run in production, so any
  workflow that could reach such an endpoint is already a configuration change
  where `telemetry.logger.level` can be set directly. Do not flag the absence of
  a runtime/debug log-level control endpoint or dynamic level toggle as a feature
  or operability gap; operators change verbosity through `telemetry.logger.level`
  config. Report only concrete bugs where the configured level is ignored or a
  public API promises runtime level mutation.
- SQL summaries follow `otelsql` driver measurements. We accept that a
  `driver.ErrSkip` fallback can count twice and report a spurious error.
  The bundled `pgx` driver does not use this fallback.
- SQL OpenTelemetry spans intentionally include statement text in
  `db.query.text` by default, including through `database/sql/pg` DI wiring.
  Statement text helps diagnose database operations and can expose literal
  values written directly in the query. Callers configuring instrumentation
  directly can set `DisableQuery` through `database/sql/telemetry.WithSpanOptions`
  to omit that attribute. The upstream zero-value `otelsql.SpanOptions`
  disables ping spans.
- When callers supply tracer or meter providers through upstream `otelsql` or
  `otelgrpc` options, those providers own filtering for their signal. The
  go-service defaults and SQL provider helpers honor request exclusions.
- SQL OpenTelemetry error recording intentionally preserves upstream `otelsql`
  error events and span status. Those events use `err.Error()` as
  `exception.message`, and PostgreSQL may echo bound parameter values in error
  text even when `DisableQuery` is set. Trace telemetry is privileged
  operator diagnostic data and should be protected by backend access controls.
  Do not flag upstream SQL error messages solely because they may contain bound
  values. Report concrete local bugs such as ignored explicit telemetry
  options, credentials or DSNs emitted independently by repository code, or
  violations of a documented sanitization promise.
- HTTP telemetry logs include the concrete request URL path for client and
  server debugging. The message uses the matched server or caller-supplied
  client route template when available. Explicitly identified HTTP RPCs can
  also log logical service and method names. HTTP clients can call arbitrary
  paths and route patterns are not always available at the logging layer.
  Do not flag path logging as a query/header/body leakage issue unless the logger starts recording
  `RawQuery`, `RequestURI`, headers, cookies, or bodies, or a specific route
  places secrets in path segments contrary to service policy.
- Upstream `otelhttp` records the client `url.full` and server `url.query`
  span attributes with a fixed set of query values redacted. Other query values
  can appear in those attributes. Attribute sanitization belongs to upstream
  unless go-service builds the attributes itself or can use a supported
  sanitization option that preserves the request. The go-service
  `ClientSpanName` formatter includes the full query string in destination-URL
  span names, including on redirects. The [telemetry guide](../../telemetry.md#http-and-grpc-spans)
  describes both behaviors.
- gRPC telemetry logging intentionally records raw error values for operator
  diagnostics. Client-facing safety is handled by gRPC status/error rendering;
  logs are backend observability data and should be protected by deployment log
  access controls. Do not flag raw gRPC error logging as a data leak unless a
  concrete code path places secrets, credentials, request bodies, or other
  prohibited sensitive values into those errors contrary to service policy.
- gRPC client telemetry intentionally includes the raw `conn.Target()` in client
  log messages to identify the configured downstream endpoint. Targets are
  expected to be configuration-controlled service addresses and must not contain
  credentials, tokens, request data, or other secrets. Do not flag raw target
  logging unless a concrete configuration or call path allows sensitive data in
  the target string.
- `telemetry/header.Map.MustSecrets` can panic if secret resolution fails during config projection.
- OpenFeature trace event attributes are produced by the upstream
  `hooks.NewTracesHook` implementation and may include semantic-convention
  fields such as the evaluation context targeting key and evaluated flag value.
  Treat this as documented upstream instrumentation behavior; protect telemetry
  exporter and backend access controls. Do not flag it as a local `feature`
  issue unless this repository adds local feature trace attribute construction,
  logs/exports those values independently, or starts promising sanitized feature
  trace events by default.
