# 🚦 Limiter

[← Back to README](../README.md)

Limiter config is `transport/limiter.Config` and is typically applied at transport level.

> [!IMPORTANT]
> Replace `transport-service-method` with `service-method` in limiter configuration, including path overrides. The removed key fails limiter construction with `ErrMissingKey`. If you share a custom limiter across protocols, use separate instances to keep identical method names in separate quota buckets.

The built-in key kinds are

- `user-id`
- `service-method`
- `ip`
- `user-agent`

Example:

```yaml
transport:
  http:
    limiter:
      kind: user-agent
      tokens: 10
      interval: 1s
      max_keys: 4096
```

> [!NOTE]
>
> - Omitting the `limiter` block disables limiting entirely; a nil config is treated as disabled.
> - `interval` is parsed as a Go duration string. Invalid values can fail fast.
> - `tokens` and `interval` use the underlying in-memory store defaults when set to zero: `1` token per `1s`. Configure positive values for explicit quotas.
> - `max_keys` caps the number of caller-derived keys that receive independent in-memory buckets. A zero value uses the default `4096`; additional distinct keys share one overflow bucket.
> - The built-in limiter is an in-memory, per-process safeguard. Use it as a last resort and prefer an external edge, gateway, ingress, load balancer, or service-mesh limiter for production abuse protection.
> - The `user-id` key uses the verified principal stored in metadata. For JWT/PASETO tokens this is the subject claim. Prefer it when authenticated identity is available.
> - The `service-method` key uses the HTTP route pattern or path, or the full gRPC method name. The standard HTTP and gRPC stacks have independent limiter stores.
> - On HTTP routes and gRPC methods that require token verification, missing or invalid tokens are rejected before rate limiting. Use an external limiter to enforce quotas on those attempts.
> - [HTTP route misses](transport.md#http-route-misses) skip token verification and still consume quota unless the path is exempt. With `user-id`, these requests share the empty user ID bucket even when a bearer token is present. Metadata parsing still rejects malformed authorization headers before rate limiting.
> - Server-side HTTP limiters set `RateLimit` and `RateLimit-Policy` headers; denied HTTP requests also set `Retry-After` when reset timing is available. Server-side gRPC limiters set `ratelimit` and `ratelimit-policy` response metadata; denied gRPC requests also attach a `google.rpc.RetryInfo` detail when reset timing is available.
> - gRPC stream limiters consume one token when the stream opens and one token for each `RecvMsg` and `SendMsg` operation. Unary HTTP and gRPC requests consume one token per request/RPC.

## Per-path quotas

For [browser sessions](tokens.md#browser-sessions), public proof and login requests share the anonymous `user-id` bucket unless they have separate path quotas. A one-token limit can let the proof request through and reject the login with 429. The example protects `POST /logout` with `auth.Session`, so the limiter charges the verified user's bucket.

On protected routes, a session and a bearer token for the same subject share the same `user-id` bucket when they use the same quota.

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

Each entry inherits omitted settings from the transport limiter. Set `kind` to change how that path groups callers. Explicit zeros for `tokens`, `interval` (`0s`), and `max_keys` select the built-in defaults of 1, 1s, and 4096 respectively.

Only the matching quota is charged. All other limited requests use the transport default. Stream opens and messages use the same selection, and existing operation exemptions still apply. Each configured path has its own in-memory store, key cap, and overflow bucket. Budget memory for the default store plus one store per path.
