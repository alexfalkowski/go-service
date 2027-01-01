# 🩺 Health

[← Back to README](../README.md)

With `module.Server`, choose the checks that each [Kubernetes probe](https://kubernetes.io/docs/reference/using-api/health-checks/) should observe. Replace `<name>` with your service name.

| HTTP path | Use it to decide |
| --- | --- |
| `/<name>/livez` | Whether to restart the process |
| `/<name>/readyz` | Whether to send traffic to this replica |
| `/<name>/healthz` | Whether the service passes your general health checks |

## Register a readiness check

If requests need PostgreSQL, add `signal.Register(registerReadiness)` to your service module. A database outage will take the replica out of rotation without failing its liveness probe.

```go
func registerReadiness(name env.Name, srv *server.Server, dbs *sql.DBs) error {
    database := checker.NewDBChecker(dbs, time.Second)
    srv.Register(name.String(), server.NewRegistration("database", time.Second.Duration(), database))
    return srv.Observe(name.String(), "readyz", "database")
}
```

Configure [`sql.pg`](sql.md) for this example. Import `server` from `github.com/alexfalkowski/go-health/v2/server` and `env`, `database/sql`, `health/checker` and `time` from go-service. Choose the checks for `healthz`, `livez` and `grpc` separately. See the [service template's health module](https://github.com/alexfalkowski/go-service-template/tree/master/internal/health) for a complete example.

For a cache dependency, use a cache connectivity check from `health/checker` with a driver that supports ping, such as Redis or ttlcache. For custom checks, use the injected application clients and pass the context supplied to `Check`. This keeps routine probe traffic out of operation telemetry.

## Check the result

Request `/<name>/readyz` on your HTTP listener. Expect HTTP 200 with the body `SERVING`. For HTTP 503, check that you registered an observer for the probe and that its checks pass. Readiness also returns 503 during shutdown so traffic can drain.

With gRPC enabled, pass the service name to check a specific service or use an empty name to check overall health.

```sh
grpcurl -plaintext -d '{"service":"<name>"}' localhost:9000 grpc.health.v1.Health/Check
```

Expect `SERVING` or `NOT_SERVING`. If you get `NotFound`, use `List` to check the registered names and statuses. Use `Watch` to follow changes. An unknown service reports `SERVICE_UNKNOWN` on the stream.

By default, gRPC health probes skip token verification. `Check` and `List` also skip rate limits. Budget for [stream limits](limiter.md) when using `Watch`.
