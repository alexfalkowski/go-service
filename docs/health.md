# 🩺 Health

[← Back to README](../README.md)

Health checks are based on [go-health](https://github.com/alexfalkowski/go-health).

The framework provides Kubernetes-style endpoints:

- `/<name>/healthz` — general serving health status
- `/<name>/livez` — liveness probe
- `/<name>/readyz` — readiness probe

Successful health responses return HTTP 200 with the plain-text body `SERVING`. Missing or failing observers return HTTP 503 with the standard go-service error response. During server shutdown, `/readyz` also returns HTTP 503 after the lifecycle starts draining so orchestrators can stop sending new traffic before the listener fully stops.

Built-in checker helpers under `health/checker` include DB connectivity checks and cache connectivity checks for pingable cache drivers such as Redis and ttlcache. Checks started by the go-service health lifecycle skip routine operation telemetry from built-in client instrumentation. Pass the injected application clients to your checkers and use the context supplied to `Check` for dependency calls. Check results still feed the configured health observers.

`module.Server` exposes the probes and manages the health server. Your service decides which checks each probe observes. For example, if your service depends on PostgreSQL, add `signal.Register(registerReadiness)` to your service module. This makes database connectivity a readiness check, so a temporary database outage can take a replica out of rotation without failing its liveness probe.

```go
func registerReadiness(name env.Name, srv *server.Server, dbs *sql.DBs) error {
    database := checker.NewDBChecker(dbs, time.Second)
    srv.Register(name.String(), server.NewRegistration("database", time.Second.Duration(), database))
    return srv.Observe(name.String(), "readyz", "database")
}
```

Here `server` is `github.com/alexfalkowski/go-health/v2/server`. Import `env`, `database/sql`, `health/checker` and `time` from go-service. The example assumes `sql.pg` is configured. Choose the checks for `healthz`, `livez` and `grpc` separately. See the [service template's health module](https://github.com/alexfalkowski/go-service-template/tree/master/internal/health) for a complete example.

When gRPC transport is enabled, `transport/grpc/health` registers the standard `grpc.health.v1.Health` service on the gRPC server. Named checks use the service name as the request `service`; an empty service checks overall gRPC health:

```sh
grpcurl -plaintext -d '{"service":"<name>"}' localhost:9000 grpc.health.v1.Health/Check
```

`Check` returns `SERVING` or `NOT_SERVING` for known services and `NotFound` for unknown services. `List` returns the current statuses for registered services. `Watch` streams status changes until the client cancels; unknown services stream `SERVICE_UNKNOWN`. Health operation RPCs bypass token verification. Unary `Check` and `List` also bypass unary server-side limiting, while health `Watch` is a stream and still uses stream limiting.

These are modeled after [Kubernetes API health endpoints](https://kubernetes.io/docs/reference/using-api/health-checks/).
