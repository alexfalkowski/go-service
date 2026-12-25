# 📡 Telemetry

[← Back to README](../README.md)

Telemetry config root is `telemetry.Config`:

```yaml
telemetry:
  attributes:
    k8s.namespace.name: payments
  metadata:
    max_value_size: 4KB
  logger: ...
  metrics: ...
  propagation: ...
  tracer: ...
```

`attributes` are plain OpenTelemetry resource labels attached to logs, metrics, and traces. They are not source strings. Fixed go-service identity attributes such as `host.id`, `service.instance.id`, `service.name`, `service.version`, and `deployment.environment.name` take precedence if the same key is configured. OTLP logs, metrics, and traces carry the OpenTelemetry semantic conventions v1.45.0 resource schema URL.

## Metadata

Request and service metadata is copied from the context to go-service logger records and trace attributes. Configure the maximum size of each exported value:

```yaml
telemetry:
  metadata:
    max_value_size: 4KB
```

When `max_value_size` is omitted or `0`, each value defaults to 1,024 bytes. Values are truncated on a UTF-8 boundary only in telemetry; the original value remains in the request context and transport metadata. Choose a value that fits the service's log and trace payload budgets: the limit applies to every metadata-bearing log record and span.

## Propagation

OpenTelemetry context propagation defaults to W3C Trace Context plus W3C Baggage for extraction and injection:

```yaml
telemetry:
  propagation:
    formats:
      - tracecontext
      - baggage
```

Mixed tracing estates can enable additional formats:

```yaml
telemetry:
  propagation:
    formats:
      - tracecontext
      - baggage
      - b3
```

Supported propagators are `tracecontext`, `baggage`, `b3`, `b3multi`, and `none`. Use `none` only as the sole value for `formats`.

B3 uses the upstream B3 propagator, which supports both single-header and multi-header B3 formats.

## Logging

Configure `telemetry.logger` and request a `*logger.Logger` in your service's constructors. The framework uses `log/slog` and includes SQL calls in operation summaries when you pass the operation context.

Supported built-in logger kinds:

- `json`
- `text`
- `tint`
- `otlp`

Supported logger levels are `debug`, `info`, `warn`, and `error`. When `level` is unset, logging defaults to `info`; unknown values fail logger construction.

### Operation logs

A configured logger automatically collects **one summary per HTTP request or gRPC call**. This works with JSON, text, tint and OTLP. Keep your existing `telemetry.logger` configuration. A service without a logger emits no summaries.

The server owns the summary. Outbound calls made with its context contribute to that record. A standalone instrumented client call owns its own summary. A gRPC stream contributes once at its terminal status, including a failure to open the stream. Each service writes its own summary and can share the trace ID through [propagation](#propagation).

#### Adopting operation logs

1. Upgrade `github.com/alexfalkowski/go-service/v4` to a release containing operation logs. Refresh vendored dependencies if your service uses them. Services using `module.Server` with a logger already have server logging.
2. For outbound calls, use the injected logger with `http.WithClientLogger(log)` or `grpc.WithClientLogger(log)` in your application's client constructor. Keep the client's TLS, timeout and retry settings. See [Sharing an HTTP client](transport.md#sharing-an-http-client).
3. Pass `req.Context()` from HTTP or the RPC context from gRPC to downstream work, including cache and SQL calls. Use methods such as `QueryContext` and `ExecContext`. Starting from `context.Background()` breaks the connection to the request.
4. Replace routine progress messages with fields on the operation. Keep audit records and other messages that must be emitted immediately as explicit log calls. Direct `slog` and `Logger.Log` calls still produce separate records.
5. Update dashboards that count individual outbound log records. For example, sum `http.calls` to count downstream HTTP calls in the summaries you retain. Use metrics for totals across all traffic when sampling is active.

For example, an orders handler calls an inventory service and records its region. The examples use `github.com/alexfalkowski/go-service/v4/telemetry/logger`. The original handler writes a separate message when it selects a region.

```go
log.Log(ctx, logger.NewText("region selected"), logger.String("region", region))
```

The updated handler adds the same field to the request summary.

```go
logger.Add(ctx, logger.String("region", region))
```

Before the upgrade, the service could emit these three records. The examples omit timestamps and other metadata for clarity.

```jsonl
{"msg":"region selected","region":"eu"}
{"msg":"http: get inventory.example.com/items","code":200,"duration":"3ms"}
{"msg":"http: get /orders","code":200,"duration":"8ms"}
```

After the change, a retained request produces one record in the orders service.

```json
{
  "msg": "http: get /orders",
  "code": 200,
  "duration": "8ms",
  "region": "eu",
  "http": {
    "calls": 1,
    "duration": "3ms"
  }
}
```

#### Jobs and commands

Use `log.Start` to group work outside a server request. Pass the returned context to the job and wait for contributing goroutines and streams before ending it. A nested start joins its parent.

```go
ctx, job := log.Start(ctx, "reconcile")
defer job.End()

logger.Add(ctx, logger.String("region", region))
err := reconcile(ctx)
if err != nil {
    job.EndWithError(err)
}
return err
```

Only the first completion writes a record. The deferred `End` handles success and records a panic before propagating it. An earlier `EndWithError` preserves the failure when the job returns an error.

#### Adding fields and measuring work

For a dependency without built-in instrumentation, use `logger.Observe(ctx, "inventory", elapsed, err)`. It increments `inventory.calls` and adds `elapsed` to `inventory.duration`. A non-nil error also increments `inventory.errors` and keeps the summary on an unsampled trace. The error text is omitted. Pass optional attributes after `err` to include diagnostic fields.

The first dot in a field name separates its group from its key. Repeated `Add` calls replace the previous value, `Increment` counts occurrences and `Duration` sums elapsed time. Root fields and metadata take precedence. The names `time`, `level`, `msg`, `id`, `name`, `version`, `environment`, `trace_id` and `span_id` are reserved for the logger. Use a group such as `item.name` for an application field that would otherwise conflict. Use stable field names and keep request data in values. Each distinct key is retained until completion. There is no fixed field count limit.

| Group | Fields contributed by go-service |
| --- | --- |
| `http`, `grpc` | Logical downstream `calls`, total `duration` and `errors` |
| `sql` | `queries`, `executions`, `transactions`, `commits`, `rollbacks`, `duration` and `errors` for instrumented drivers |
| `redis` | Command `count`, `duration` and `errors` for the Redis cache driver. The first command includes connection setup time. The handshake adds no separate command. A missing key is a cache miss |
| `cache` | Logical `hits`, `misses`, successful `writes` and `errors` |
| `retry` | `attempts` including the first, `count` for additional attempts and `exhausted` |
| `breaker` | `rejected` and the number rejected while `open` |
| `limiter` | `rejected` and the most recent `remaining` allowance |

Only observed fields appear. Overlapping calls can sum to more than the root duration. SQL driver registration enables instrumentation for operation logs even when tracing and metrics are disabled. SQL text, Redis arguments and cache keys are omitted from these groups.

A failed connection or an error reported when closing rows increments `sql.errors`. Connection setup and row lifetime stay outside `sql.duration`.

When an HTTP handler records an error and then panics, the summary retains the panic in `error` and the earlier diagnostic in `request_error`.

The framework records retries, circuit breaker rejections, rate limits and cache outcomes automatically. Use `logger.Observe` only for work that the framework does not already measure.

#### Verifying summaries and sampling

With the log level set to `info`, send a request to a normal application route that makes a downstream call. Check the logs from the calling service.

| What you see | What to check |
| --- | --- |
| A single summary with the expected `http.calls` or `grpc.calls` | The client joined the request. A separate service can emit its own server summary. |
| Separate client and server records in the same service | Check that the outgoing call uses the request context. Check for direct log calls and duplicate middleware. |
| A missing client group | Check `WithClientLogger` and wait for the call or stream to finish before returning. |
| No successful summary | Check [request exclusions](#filter-incoming-request-telemetry), log level and the sampling decision on the active trace. Health and metrics routes skip routine request logging. |
| The job has no dependency fields | Pass the context returned by `log.Start` to each dependency and wait for all work to finish. |

A successful operation follows the sampled flag of its valid OpenTelemetry trace. Without a valid trace it follows the logger's level. To verify the difference, compare a successful request on a sampled trace with one on an unsampled trace. Only the sampled success should appear.

A standalone gRPC call without an incoming trace uses the first attempt's trace and sampling decision across retries. Calls inside a request or job follow that operation's sampling decision.

Repeat the unsampled request with a failing dependency. Warnings, errors, recovered panics and recorded dependency failures bypass trace sampling. A handled dependency failure keeps the root's original level. For example, a successful fallback may log at `info` with `http.errors` set. The configured log level still applies, so a `warn` threshold hides that record.

### JSON logger

```yaml
telemetry:
  logger:
    kind: json
    level: info
```

### Text logger

```yaml
telemetry:
  logger:
    kind: text
    level: info
```

### OTLP logger

Rename `url` to `endpoint` under `telemetry.logger`, `telemetry.metrics`, and `telemetry.tracer` when migrating an existing config. In Go config literals and field access, use `Endpoint`.

```yaml
telemetry:
  logger:
    kind: otlp
    level: info
    protocol: http
    endpoint: http://localhost:4318/v1/logs
    http_timeout: 10s
    batch_timeout: 5s
    export_timeout: 30s
    max_queue_size: 2048
    max_export_batch_size: 512
    headers:
      Authorization: env:OTLP_LOGS_AUTH
```

> [!NOTE]
>
> - `batch_timeout`, `export_timeout`, `max_queue_size`, and `max_export_batch_size` tune the OTLP batch export pipeline and apply only when `kind` is `otlp`. When a value is unset or zero, the OpenTelemetry SDK default is used (queue `2048`, batch `512`). A nonzero `batch_timeout` must use whole-second precision. Explicit queue and batch limits may be at most `8192` and `2048`, respectively; the effective batch may not exceed the effective queue.
> - `http_timeout` bounds one OTLP/HTTP export request. It defaults to `10s` when unset or zero and does not apply to OTLP/gRPC.
> - `headers` values are source strings.
> - Telemetry header maps are resolved during config projection; unset `env:` values and unreadable `file:` values fail fast (panic during startup).
> - After resolution, go-service passes header names and values to the selected exporter without validating HTTP or gRPC syntax. Use headers valid for the selected protocol; an exporter may report invalid syntax only when it attempts an export, not during startup.

> [!WARNING]
> OTLP exporters reject non-loopback `http://` endpoints when headers are configured. Use HTTPS for remote collectors that require authorization headers; cleartext with headers is accepted only for local loopback endpoints. OTLP/HTTP exporters do not follow redirects; configure the final collector URL.
>
> OTLP/gRPC exporters use `protocol: grpc` and a `host:port` endpoint such as `localhost:4317`. Header-bearing remote gRPC endpoints require the signal's `tls` config; loopback gRPC endpoints may still use cleartext.
>
> OTLP exporter endpoints must be set in go-service config fields such as `telemetry.logger.endpoint`, `telemetry.metrics.endpoint`, and `telemetry.tracer.endpoint`. Standard OpenTelemetry endpoint environment variables such as `OTEL_EXPORTER_OTLP_ENDPOINT` are not used as fallback sources. Configure OTLP/HTTP request timeouts and TLS material with `http_timeout` and `tls`; corresponding OpenTelemetry timeout and certificate environment variables are not projected into go-service config.

OTLP exporters can use the same TLS source-string model as other go-service clients. HTTP exporters require an `https://` URL for TLS, while gRPC exporters use `protocol: grpc`:

```yaml
telemetry:
  tracer:
    kind: otlp
    protocol: grpc
    endpoint: collector.example.com:4317
    tls:
      ca: file:/etc/otel/ca.pem
      cert: file:/etc/otel/client.crt
      key: file:/etc/otel/client.key
      server_name: collector.example.com
    headers:
      Authorization: env:OTLP_TRACES_AUTH
```

Use the same `tls` shape under `telemetry.logger` or `telemetry.metrics` for OTLP/HTTPS or OTLP/gRPC.

## Metrics

Supported metrics kinds:

- `prometheus`
- `otlp`

### Dashboard migration for OpenTelemetry Contrib v0.73.0

- To keep collecting HTTP body-size metrics, list the names you use in the comma-separated `OTEL_GO_X_HTTP_METRICS_OPTIN` environment variable. It accepts `http.client.request.body.size`, `http.server.request.body.size`, and `http.server.response.body.size`.
- To keep `url.scheme` on HTTP client metrics, include `url.scheme` in `OTEL_GO_X_HTTP_METRIC_ATTRIBUTES_OPTIN`.
- Update gRPC span and metric queries from `rpc.response.status_code` to `rpc.status_code`.
- For host memory usage and utilization, use `system.memory.state=available` in place of `system.memory.state=free`. The `available` state includes reclaimable memory.

See the [OpenTelemetry Contrib release notes](https://github.com/open-telemetry/opentelemetry-go-contrib/releases/tag/v1.48.0) for the full set of instrumentation changes.

### Filesystem metrics on Linux

With metrics enabled on Linux amd64 and arm64, go-service measures writable directory mounts that Linux lists with a `/dev/` source in the service process's mount table. This includes Kubernetes block storage volumes mounted that way. The configured Prometheus or OTLP exporter carries these metrics without any extra settings.

Collection uses [go-linux](https://github.com/alexfalkowski/go-linux/blob/v7.21.0/docs/file.md) to read the process's mount table and check each opened directory against its mount ID. The process needs access to `/proc` and permission to call `openat2`, `statx` with `STATX_MNT_ID`, and `fstatfs`. A missing mount ID or a failed check skips that mount. Other operating systems and architectures emit no filesystem samples.

`system.filesystem.limit` reports total bytes. `system.filesystem.usage` reports bytes in the `free`, `reserved`, and `used` states. For capacity alerts, use the `free` state, which reflects space available to an unprivileged process. Group the metrics by `system.filesystem.mountpoint` and service instance. Each reading describes the capacity Linux reports for the mounted directory, which can reflect a filesystem project quota. Replicas that share a volume can report the same capacity, so summing their readings can overcount it. The SDK limits each instrument to 2,000 data points by default. Each mount uses three usage points. Once the limit is reached, additional series share an `otel.metric.overflow=true` point with no mountpoint label.

Collection skips FUSE filesystems (including block-backed `fuseblk`), read-only mounts, file mounts, and mounts that cannot be read for that sample. The usual container overlay, memory-backed, virtual, and network mounts have no `/dev/` source and are also skipped. Mount and device paths containing invalid UTF-8 are exported as Go-quoted strings with byte escapes.

The default Linux sampler waits up to 100 ms for a filesystem scan. If the scan is still running, the exporter can use the last completed scan for up to two minutes from its start. After that, filesystem series are omitted until a fresh scan completes. Other instruments continue to report during a stalled scan.

For a manually configured meter, `fs.StartWithSampler(meter, sampler)` accepts an `fs.Sampler` that supplies `[]fs.Sample` on each collection. This works on any platform and skips Linux mount discovery. Use it once per meter. The standard metrics provider already calls `fs.Start` with the platform sampler.

OpenTelemetry waits for a custom sampler's `Sample` method to return before it can finish collecting metrics. Honor context cancellation and deadlines, set a time limit even when the reader supplies no deadline, and manage any snapshot reuse in the sampler.

### Prometheus

```yaml
telemetry:
  metrics:
    kind: prometheus
    prometheus:
      without_suffixes: true
      without_target_info: true
      without_scope_info: true
```

When Prometheus is enabled on HTTP transport, metrics are exposed at `/<name>/metrics`.

The optional `prometheus` block shapes exporter output for compatibility with an existing Prometheus/Grafana/alerting stack. `without_suffixes` drops unit (for example `_seconds`, `_bytes`) and `_total` counter suffixes from metric names, `without_target_info` omits the `target_info` metric, and `without_scope_info` omits the `otel_scope_name`/`otel_scope_version` labels. When the `prometheus` block is omitted, the exporter keeps its default OpenTelemetry-conventional output.

### OTLP metrics

```yaml
telemetry:
  metrics:
    kind: otlp
    protocol: http
    endpoint: http://localhost:9009/otlp/v1/metrics
    http_timeout: 10s
    interval: 30s
    timeout: 5s
    max_export_batch_size: 1000
    headers:
      Authorization: env:OTLP_METRICS_AUTH
```

`interval` and `timeout` apply only to OTLP push metrics. `http_timeout` bounds an OTLP/HTTP request. When `interval` or `timeout` is unset or zero, the OpenTelemetry SDK default is used; `http_timeout` defaults to `10s`. A nonzero `interval` must use whole-second precision.

`max_export_batch_size` caps the number of metric data points per OTLP export request over HTTP or gRPC. A positive value overrides the OpenTelemetry SDK's `OTEL_METRIC_EXPORT_MAX_BATCH_SIZE` environment variable. If the YAML field is omitted or zero, the SDK uses a positive integer from the environment variable when available. Batches have no point limit when neither setting provides a positive value. Negative YAML values are invalid.

### Histogram buckets

Override the default histogram bucket boundaries per instrument with an ordered `telemetry.metrics.views` list. Each `pattern` uses OpenTelemetry name matching, including `*` wildcards:

```yaml
telemetry:
  metrics:
    views:
      - pattern: http.server.request.duration
        boundaries: [0.005, 0.01, 0.05, 0.1, 0.5, 1, 5]
      - pattern: "rpc.*.duration"
        boundaries: [0.01, 0.1, 1]
```

Boundaries are in the instrument's unit (seconds for duration histograms, bytes for size histograms) and should be listed in increasing order. Views apply to histogram instruments regardless of metrics kind; an unset or empty list keeps the OpenTelemetry SDK default buckets. Views are evaluated in list order; the first matching view is applied. Migrate the previous map form by making each map entry a list item with `pattern` and `boundaries` fields.

go-service passes configured boundaries to OpenTelemetry unchanged and does not validate their order. Boundaries should be increasing: the supported OpenTelemetry SDK reports duplicate or decreasing boundaries through its global error handler and uses its default histogram aggregation for the matching instrument; configuration and startup do not fail.

## Tracing

Tracing supports OTLP exporter config:

```yaml
telemetry:
  tracer:
    kind: otlp
    protocol: http
    endpoint: http://localhost:4318/v1/traces
    http_timeout: 10s
    batch_timeout: 5s
    export_timeout: 30s
    max_queue_size: 2048
    max_export_batch_size: 512
    sampler:
      kind: ratio
      ratio: 0.25
    headers:
      Authorization: env:OTLP_TRACES_AUTH
```

> [!NOTE]
> `batch_timeout`, `export_timeout`, `max_queue_size`, and `max_export_batch_size` tune the OTLP batch span export pipeline. When a value is unset or zero, the OpenTelemetry SDK default is used (queue `2048`, batch `512`). A nonzero `batch_timeout` must use whole-second precision. Explicit queue and batch limits may be at most `8192` and `2048`, respectively; the effective batch may not exceed the effective queue.
>
> `http_timeout` bounds one OTLP/HTTP export request. It defaults to `10s` when unset or zero and does not apply to OTLP/gRPC.
>
> OTLP exporters default to `protocol: http`. Set `protocol: grpc` and use a `host:port` value for `endpoint`, such as `localhost:4317`, to export through OTLP/gRPC.
>
> Supported sampler kinds:
>
> - `always_on`: record every trace.
> - `always_off`: drop every trace.
> - `ratio`: follow an incoming parent span's sampled decision when the request already has trace context; otherwise record the configured fraction of new root traces. Set `ratio` between `0` and `1`, where `0` drops new root traces and `1` records all new root traces.
>
> When `sampler` is omitted, go-service preserves the OpenTelemetry SDK default sampler and SDK sampler environment handling.

### HTTP and gRPC spans

HTTP server spans use the method and matched route, such as `GET /repos/{owner}/{repo}`. Outbound HTTP span names start with the HTTP method. A valid RPC method supplied by `net/http/meta.WithRPCMethod` takes precedence over a `net/http/meta.WithURLTemplate` hint for the rest of the name. With neither hint, the HTTP RPC client infers a name from a two-segment path whose service and method are RPC identifiers, such as `/greet.v1.Greeter/SayHello`. For a parameterized route, pass a template such as `/jobs/{id}/retry` to group calls across job IDs. Other requests use the method and destination URL, such as `GET https://api.github.com/installation/repositories?per_page=100`. The span name includes the query string and omits URL user information and fragments. A URL template groups initial requests under a stable name. Redirects always use the URL of the current hop. For non-standard HTTP methods, the method label is `HTTP`.

The upstream `otelhttp` instrumentation redacts values for `X-Amz-Signature`, `X-Amz-Credential`, `X-Amz-Security-Token`, `sig`, and `X-Goog-Signature` in the client `url.full` and server `url.query` span attributes. It matches keys case-sensitively. Other query values can appear in those attributes. URL-based span names can still contain the original values for the redacted keys.

HTTP client network timings such as DNS, connection setup, and TLS appear as child spans under the outbound request. gRPC spans use the fully qualified RPC method, such as `greet.v1.GreeterService/SayHello`.

## Filter incoming request telemetry

Registered HTTP and gRPC operations, such as health checks and the Prometheus scrape endpoint, automatically skip server request logs, spans, and metrics.

Each service module can use `signal.Register` to add rules to the shared filter at startup. A request is excluded when any rule matches its HTTP route pattern or full gRPC method name. This example excludes an HTTP route by its registered pattern.

```go
signal.Register(func(filter *telemetry.RequestFilter) {
    filter.Exclude(func(req telemetry.Request) bool {
        return req.Pattern == "GET /internal/ping"
    })
})
```

An excluded request still runs through the transport and its handler. When tracing or metrics are enabled, the configured propagator still extracts incoming trace context and baggage for the handler and its downstream calls. Rules can run concurrently after startup.

Built-in HTTP, gRPC, SQL, and Redis client instrumentation honors the exclusion when calls use the marked context. This skips client spans, operation metrics, and routine HTTP and gRPC outcome logs. HTTP and gRPC clients still propagate trace context and baggage, and shared pool statistics and driver diagnostics continue to describe the running clients. Redis pool dials that run in a background context still emit dial spans and timings.

Background health checks started by go-service carry the same exclusion for their startup and periodic runs. Custom checkers should pass their `Check` context to client calls. Application instrumentation can use `telemetry.IsRequestExcluded(ctx)` to honor the same policy.

## Telemetry libraries used

- <https://pkg.go.dev/go.opentelemetry.io/contrib/instrumentation/runtime>
- <https://pkg.go.dev/go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp>
- <https://pkg.go.dev/go.opentelemetry.io/contrib/instrumentation/net/http/httptrace/otelhttptrace>
- <https://pkg.go.dev/go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc>
- <https://github.com/redis/go-redis/tree/master/extra/redisotel>
- <https://github.com/XSAM/otelsql>

## Dependencies

![Dependencies](../assets/telemetry.png)
