# 🚩 Feature flags (OpenFeature)

[← Back to README](../README.md)

To evaluate flags, request `*openfeature.Client` in your component's constructor. Choose a fallback value for each flag that lets the service run if the provider is unavailable.

## Connect a provider

1. Choose an OpenFeature provider. Register your provider constructor with `signal.Constructor` alongside `module.Server` or `module.Client`.
2. Request `*feature.Config` in that constructor and use the settings your provider supports to configure its client. Return the provider as `openfeature.FeatureProvider`. Go Service handles startup and shutdown.
3. Configure the provider under `feature`. This example connects to a local provider with mutual TLS and sets [retries and a circuit breaker](transport.md#client-retries).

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
    cert: file:/run/secrets/client-cert.pem
    key: file:/run/secrets/client-key.pem
    ca: file:/run/secrets/rootCA.pem
    server_name: localhost
```

If flags always use their defaults, check that your application registered a provider and supplied its settings. Adding a `feature` block alone does not select a provider. An empty `feature:` leaves the settings disabled.
