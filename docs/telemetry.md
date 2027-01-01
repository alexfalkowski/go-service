# 📡 Telemetry

[← Back to README](../README.md)

Start with JSON logs so you can check one request from end to end. Add [metrics](#metrics) for dashboards and [tracing](#tracing) to follow requests across services. Both `module.Server` and `module.Client` use these settings.

```yaml
telemetry:
  logger:
    kind: json
    level: info
```

Send a request and look for its [operation summary](#operation-logs) on standard output. JSON, text and tint logs include service identity fields. To add a field to a request summary, use [`logger.Add`](#adding-fields-and-measuring-work). Custom [OpenTelemetry resource attributes](#otlp-logger) do not appear in these logs.

## Metadata

Limit the size of each request or service metadata value included in logs and spans. For example, allow up to 4 KB per value.

```yaml
telemetry:
  metadata:
    max_value_size: 4KB
```

Omit `max_value_size` or set it to `0` for the default of 1,024 bytes per value. Longer values are cut at a UTF-8 boundary in logs and spans. Your handlers still receive the original values.

## Propagation

Keep the default W3C Trace Context and Baggage formats if all your services use them.

```yaml
telemetry:
  propagation:
    formats:
      - tracecontext
      - baggage
```

To follow a request through services that also use B3, add `b3` to the list.

```yaml
telemetry:
  propagation:
    formats:
      - tracecontext
      - baggage
      - b3
```

Choose `b3` for single-header B3 or `b3multi` for multiple headers. To disable propagation, set `formats: [none]`.

## Logging

Choose `json`, `text`, `tint` or `otlp` under `telemetry.logger.kind`. Set `level` to `debug`, `info`, `warn` or `error`. The default is `info`. An unknown level prevents startup.

Request `*logger.Logger` from `telemetry/logger` in components that write application logs. Pass the request context to downstream calls so you can see their contribution to the same operation.

### Operation logs

A configured logger automatically collects **one summary per HTTP request or gRPC call**. This works with JSON, text, tint and OTLP. Keep your existing `telemetry.logger` configuration. A service without a logger emits no summaries.

Look in the receiving service for the request summary. A standalone client call produces its own summary. For a gRPC stream, look for the final status when the stream closes or fails to open. Use the [trace ID](#propagation) to correlate summaries across services.

#### Adopting operation logs

1. Configure a logger. `module.Server` already includes request logging.
2. For outbound calls, use the injected logger with `http.WithClientLogger(log)` or `grpc.WithClientLogger(log)` in your application's client constructor. Keep the client's TLS, timeout and retry settings. See [Sharing an HTTP client](transport.md#sharing-an-http-client).
3. Pass `req.Context()` from HTTP or the RPC context from gRPC to downstream work, including cache and SQL calls. Use methods such as `QueryContext` and `ExecContext`. Starting from `context.Background()` breaks the connection to the request.
4. Add routine progress fields to the operation. Keep explicit log messages for audit records and events that need immediate attention.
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

Defer `End` so successful jobs and panics are recorded. On failure, call `EndWithError` before returning. You still get one record for the job.

#### Adding fields and measuring work

For a dependency without built-in instrumentation, use `logger.Observe(ctx, "inventory", elapsed, err)` to track call count, total duration and errors under `inventory`. A failure keeps the summary even on an unsampled trace. Supply diagnostic fields after `err` if you need more context. The summary omits the error text.

Choose stable field names such as `item.name`. Put request data in values to avoid retaining a new key for every item. Use `Add` for the latest value, `Increment` for a count and `Duration` for total elapsed time. If a field is missing, check for a conflict with metadata or a reserved field such as `time`, `level`, `msg`, `id`, `name`, `version`, `environment`, `trace_id` or `span_id`.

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
| Separate client and server records in the same service | Pass the request context to the client. Check for extra log calls or duplicate middleware. |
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

Set `endpoint` to your collector’s log ingestion URL. If you are upgrading, rename `url` to `endpoint` under `telemetry.logger`, `telemetry.metrics` and `telemetry.tracer`.

```yaml
telemetry:
  attributes:
    k8s.namespace.name: payments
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

Look for `k8s.namespace.name=payments` on the resource in your collector. Use `telemetry.attributes` for literal resource labels shared by OTLP logs, metrics and traces. Service identity fields such as `host.id`, `service.instance.id`, `service.name`, `service.version` and `deployment.environment.name` take precedence over labels with the same names.

### Configure OTLP exports

- For logs and traces, tune `batch_timeout`, `export_timeout`, `max_queue_size` and `max_export_batch_size` together. The default queue holds 2,048 records and the default batch holds 512. Use whole seconds for `batch_timeout`. Keep the queue at or below 8,192 and the batch at or below 2,048. The batch must fit in the queue.
- For HTTP, `http_timeout` limits one export request. The default is 10 seconds.
- Use [source strings](configuration.md#source-strings) for authorization headers. An unset environment variable or unreadable file prevents startup. Verify that the collector receives a test export because malformed headers may fail only on the first request.

> [!WARNING]
> When sending headers to a remote collector, use HTTPS or enable TLS for gRPC. Only loopback endpoints accept headers over cleartext. Set the final HTTP URL because exporters do not follow redirects.

Set each signal's `endpoint` in the service configuration. For HTTP, use the full ingestion URL. For gRPC, set `protocol: grpc` and supply `host:port`. Configure TLS and HTTP timeouts here as well. Standard OpenTelemetry environment variables such as `OTEL_EXPORTER_OTLP_ENDPOINT` do not supply these settings.

This example sends traces to a gRPC collector with mutual TLS.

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

Choose [Prometheus](#prometheus) to let a scraper collect metrics over HTTP or [OTLP](#otlp-metrics) to push them to a collector.

### Dashboard migration for OpenTelemetry Contrib v0.73.0

- To keep collecting HTTP body-size metrics, list the names you use in the comma-separated `OTEL_GO_X_HTTP_METRICS_OPTIN` environment variable. It accepts `http.client.request.body.size`, `http.server.request.body.size`, and `http.server.response.body.size`.
- To keep `url.scheme` on HTTP client metrics, include `url.scheme` in `OTEL_GO_X_HTTP_METRIC_ATTRIBUTES_OPTIN`.
- Update gRPC span and metric queries from `rpc.response.status_code` to `rpc.status_code`.
- For host memory usage and utilization, use `system.memory.state=available` in place of `system.memory.state=free`. The `available` state includes reclaimable memory.

See the [OpenTelemetry Contrib release notes](https://github.com/open-telemetry/opentelemetry-go-contrib/releases/tag/v1.48.0) for the full set of instrumentation changes.

### Filesystem metrics on Linux

On Linux amd64 and arm64, enable Prometheus or OTLP to monitor writable directory mounts backed by a `/dev/` device, including eligible Kubernetes block volumes. No additional configuration is needed. Other platforms do not report these metrics.

If a volume is missing, check the service's mount table and access to `/proc`. The process needs permission to use `openat2`, `statx` with `STATX_MNT_ID` and `fstatfs`. A mount that cannot be identified or read is skipped.

`system.filesystem.limit` reports total bytes. `system.filesystem.usage` reports bytes in the `free`, `reserved`, and `used` states. For capacity alerts, use the `free` state, which reflects space available to an unprivileged process. Group the metrics by `system.filesystem.mountpoint` and service instance. Each reading describes the capacity Linux reports for the mounted directory, which can reflect a filesystem project quota. Replicas that share a volume can report the same capacity, so summing their readings can overcount it. The SDK limits each instrument to 2,000 data points by default. Each mount uses three usage points. Once the limit is reached, additional series share an `otel.metric.overflow=true` point with no mountpoint label.

Collection skips FUSE filesystems (including block-backed `fuseblk`), read-only mounts, file mounts, and mounts that cannot be read for that sample. The usual container overlay, memory-backed, virtual, and network mounts have no `/dev/` source and are also skipped. Mount and device paths containing invalid UTF-8 are exported as Go-quoted strings with byte escapes.

A scan that takes longer than 100 ms can leave you seeing the previous reading for up to two minutes from the start of that reading. After that, filesystem series disappear until a scan completes. Other metrics continue to report.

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

Scrape `/<name>/metrics` on the HTTP listener. Omit the `prometheus` block to keep the default OpenTelemetry names and labels. If you need to match existing dashboards, choose the settings that fit your queries.

- Use `without_suffixes` to drop unit suffixes such as `_seconds` or `_bytes` and the `_total` counter suffix.
- Use `without_target_info` to omit the `target_info` metric.
- Use `without_scope_info` to omit the `otel_scope_name` and `otel_scope_version` labels.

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

Choose how often to push metrics with `interval` and how long to wait for an export with `timeout`. Use whole seconds for `interval`. Zero or omitted values keep the SDK defaults. For OTLP/HTTP, `http_timeout` limits a single request and defaults to `10s`.

If a collector rejects large batches, set `max_export_batch_size` to a positive number of data points per request. This overrides `OTEL_METRIC_EXPORT_MAX_BATCH_SIZE`. Without a positive limit in either place, an export can include all points. Negative values in the configuration fail validation.

### Histogram buckets

Choose histogram boundaries that match your dashboard thresholds. Set `telemetry.metrics.views` to an ordered list of instrument names or wildcard patterns.

```yaml
telemetry:
  metrics:
    views:
      - pattern: http.server.request.duration
        boundaries: [0.005, 0.01, 0.05, 0.1, 0.5, 1, 5]
      - pattern: "rpc.*.duration"
        boundaries: [0.01, 0.1, 1]
```

List boundaries in increasing order, using the instrument's unit, such as seconds for duration or bytes for size. Duplicate or decreasing boundaries can leave you with default buckets even when startup succeeds. Check the exported histogram.

Put specific patterns before broader wildcards. Only the first match applies. Omit `views` to keep the default buckets. To migrate from the old map format, turn each entry into one list item with `pattern` and `boundaries`.

## Tracing

Set `telemetry.tracer.endpoint` to your collector’s trace ingestion URL. See [OTLP exports](#configure-otlp-exports) for TLS, headers, timeouts and batching.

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

Choose a sampling policy for the volume of traces you want to export.

- `always_on` records every trace.
- `always_off` drops every trace.
- `ratio` follows an incoming parent decision and samples a fraction of new root traces. Choose a number between `0` and `1`. For example, `0.1` samples about one in ten new traces.

Omit `sampler` to keep the OpenTelemetry SDK defaults and sampler environment settings.

### HTTP and gRPC spans

Search for HTTP server spans by method and matched route, such as `GET /repos/{owner}/{repo}`. For gRPC, search by the fully qualified method, such as `greet.v1.GreeterService/SayHello`. Expand an outbound HTTP span to see DNS, connection and TLS timings.

Group outbound HTTP requests across IDs with a URL template such as `/jobs/{id}/retry`. See [HTTP request logs](transport.md#http-request-logs) for how to annotate a call. An RPC method takes precedence over a URL template. Redirects use the destination URL of each hop.

> [!WARNING]
> Keep sensitive values out of URLs. Query values can appear in span names even when the corresponding attributes are redacted. Redaction in `url.full` and `url.query` covers only the case-sensitive keys `X-Amz-Signature`, `X-Amz-Credential`, `X-Amz-Security-Token`, `sig` and `X-Goog-Signature`.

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
