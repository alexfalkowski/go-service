# 🚩 Feature flags (OpenFeature)

[← Back to README](../README.md)

Choose an OpenFeature provider for your service. Register its constructor in your application module with `signal.Constructor`. The constructor receives `*feature.Config` and returns an `openfeature.FeatureProvider`. The framework registers the provider with OpenFeature and manages its lifecycle. Request `*openfeature.Client` in the components that evaluate flags.

Configure your provider under `feature`. The available client settings are listed below.

- `endpoint`
- `timeout`
- `retry`
- `breaker`
- `limiter`
- `tls`
- `token`
- `options`

Example:

```yaml
feature:
  endpoint: localhost:9000
  timeout: 10s
  breaker:
    max_requests: 2
    interval: 15s
    timeout: 5s
    consecutive_failures: 4
  retry:
    backoff: 100ms
    timeout: 1s
    attempts: 3
  tls:
    cert: file:test/certs/client-cert.pem
    key: file:test/certs/client-key.pem
    ca: file:test/certs/rootCA.pem
    server_name: localhost
```

> [!NOTE]
> An empty `feature:` block leaves feature configuration disabled. The settings apply to the provider your application supplies.
