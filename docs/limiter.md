# 🚦 Limiter

[← Back to README](../README.md)

Set `transport.http.limiter` or `transport.grpc.limiter` to limit requests on that server. Each transport has its own quotas on each replica. Omit the block to disable limiting. Use a gateway or other shared limiter for deployment-wide quotas and abuse protection.

| Choose `kind` | To share a quota across |
| --- | --- |
| `user-id` | Requests from the same verified user. For JWT and PASETO this is the subject. |
| `service-method` | Requests for the same HTTP route pattern or path, or the same full gRPC method name. |
| `ip` | Requests from the same client IP address. Check which address your proxy forwards. |
| `user-agent` | Requests with the same user agent. Many clients can share this value. |

When upgrading, replace `transport-service-method` with `service-method` everywhere, including path overrides. The old name prevents startup.

This example allows ten HTTP requests per second for each user agent on each replica.

```yaml
transport:
  http:
    limiter:
      kind: user-agent
      tokens: 10
      interval: 1s
      max_keys: 4096
```

Set positive values for `tokens` and `interval` to choose a quota. Use a Go duration such as `1s` or `5m`. Zero values select the defaults of one token and one second. Set `max_keys` to bound memory usage. After the first 4,096 distinct keys by default, additional keys share one overflow quota.

## Check a rate limit

- For HTTP, inspect `RateLimit` and `RateLimit-Policy`. On HTTP 429, wait for the time indicated by `Retry-After` when present.
- For gRPC, inspect the `ratelimit` and `ratelimit-policy` response metadata. Use the delay in `google.rpc.RetryInfo` when provided.
- Allow one token per unary request. For streams, budget one token to open the stream and another for each message sent or received.

Protected endpoints reject missing or invalid tokens before applying the limit. Limit those attempts at the gateway. [HTTP route misses](transport.md#http-route-misses) still consume quota unless exempt. With `user-id`, they share the anonymous quota even when the request includes a bearer token. Malformed authorization headers are rejected before limiting.

## Per-path quotas

For [browser sessions](tokens.md#limit-login-attempts), give the public proof and login routes separate quotas. Otherwise, both share the anonymous `user-id` quota and a one-token limit can block login immediately after the proof request. On protected routes, a session and a bearer token for the same subject share the same `user-id` quota unless you set separate path limits.

Use `limiter.paths` to give an HTTP route or gRPC method its own quota. For example, these servers allow each verified user 100 requests per second on the default quota and 5 creates per minute on each transport.

```yaml
transport:
  http:
    limiter:
      kind: user-id
      tokens: 100
      interval: 1s
      paths:
        "GET /users/{id}":
          tokens: 50
        "POST /users":
          tokens: 5
          interval: 1m
  grpc:
    limiter:
      kind: user-id
      tokens: 100
      interval: 1s
      paths:
        "/users.v1.Users/Create":
          tokens: 5
          interval: 1m
```

On HTTP servers, use the registered pattern, including its method prefix when present. Requests for `GET /users/123` and `GET /users/456` share the same user's 50-token quota. For gRPC, use the full method name including the leading slash.

HTTP route misses use the default quota unless the path is exempt. With `service-method`, each missed path has a separate key from any registered route, even when their decoded paths are identical.

HTTP clients use the URL path. Configure `"/"` to give `https://example.com` and `https://example.com/` the same root quota. Empty keys are invalid. Without a `"/"` entry, the default quota keeps the original URL path for key selection.

Omit a setting to inherit it from the transport. Set `kind` to group requests differently on one path. Explicit zeros for `tokens`, `interval` (`0s`) and `max_keys` select the built-in defaults of 1, 1s and 4096 respectively.

A matching path uses only its own quota, including for stream opens and messages. Other limited requests use the transport default. Budget memory for the default quota and for each configured path, since each has a separate key limit and overflow quota.
