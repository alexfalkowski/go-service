# 🎫 Tokens

[← Back to README](../README.md)

> [!WARNING]
> **Breaking change. Authentication is opt-in.** An HTTP route without an authentication option is public. A gRPC method is public unless it has a method or service requirement. Public endpoints skip token verification and Casbin, even if the caller sends a valid bearer token.

**Upgrading endpoint grants** — [Migrate to named permissions](#access-control-casbin) before starting the new server. The model is embedded. Protected endpoints without a named permission deny access even with a valid credential.

Before upgrading, review all route and service registrations, including MVC assets and internal RPCs. Remove `token.kind` from server and client configuration. Configure one or more of `jwt`, `paseto` and `opaque` under each transport's `token` block. These settings supply verifiers. Only an explicit policy requires a credential and a matching [Casbin grant](#access-control-casbin).

For all three kinds, the HTTP server checks tokens and access policy on matched protected routes. If token verification fails or the access check finds no verified user ID, the server returns HTTP 401 with `WWW-Authenticate: Bearer`. A missing policy or a denied grant returns HTTP 403 without a challenge. Policy evaluation errors return HTTP 500. [HTTP route misses](transport.md#http-route-misses) keep the router's 404 or 405 response without requiring a token.

## Upgrading Go token constructors

Follow the [transport import migration](transport.md#migrating-transport-imports) for token implementations and the shared Casbin controller.

Import `github.com/alexfalkowski/go-service/v4/transport/auth` for `auth.Kind` and its constants. Replace `token.Kind` and the corresponding `token.JWT`, `token.Paseto`, `token.Opaque` and `token.None` values. Replace each use of `token.Inherit` with the credential the endpoint requires, or omit the policy for public access. On gRPC methods, omission keeps any service requirement.

The server modules build verifier maps keyed by `auth.Kind`. For outbound clients, choose the generator for each destination. The transport modules no longer supply a default generator or verifier. Pass the kind directly to `NewToken` in `transport/token`, `transport/http/token` or `transport/grpc/token`. Remove calls to `token.ParseKind` and reads of `cfg.Token.Kind`.

If you construct the middleware directly, replace `transport/http.NewTokenMap`, `transport/http.NewToken` and `transport/grpc.NewToken` with each transport's `NewVerifierMap(params)`. Remove `transport/http/token.Module` from custom bundles. For gRPC, use `ServerParams.Verifiers` and call `transport/grpc/token.NewServer(policy, verifiers, controller)` without a separate default verifier.

In a custom HTTP middleware chain, [resolve the route pattern](transport.md#http-route-policy) before checking authentication and access. An empty `req.Pattern` selects `auth.None`.

When you pass the injected `env.UserID` to `WithClientTokenGenerator`, HTTP and gRPC clients use it as the JWT or PASETO subject (`sub`). With `SERVICE_NAME=reports`, the default subject is now `service:reports`. A non-empty `SERVICE_USER_ID` overrides the entire subject. `SERVICE_ID` identifies a running instance in telemetry. Opaque tokens keep the subject configured in the server registry.

> [!IMPORTANT]
> Before upgrading clients that used the old default, review [Casbin grants](#access-control-casbin) and role memberships for both `reports` and `service:reports`. Grant the new subject the intended access before switching clients. To keep the old subject during migration, set `SERVICE_USER_ID=reports`.

For example, with `token` imported from `transport/token` and `http` from `transport/http`, pass this option to your HTTP client constructor. The same pattern works with `grpc.WithClientTokenGenerator`.

```go
generator := token.NewToken(cfg.Token, auth.Opaque, fs, gen, name)
option := http.WithClientTokenGenerator(userID, generator)
```

The HTTP and gRPC token packages no longer provide `NewGenerator` or `NewVerifier`. Pass a non-nil `*Token` directly as the generator or verifier. `NewToken` returns `nil` for a nil config, `auth.None` or an unknown kind. Check the pointer before assigning it to an interface, since an interface holding a nil pointer is non-nil. For clients that send no token, omit `WithClientTokenGenerator`.

## Selecting a token kind per HTTP route

To accept an opaque token from a reporting integration on one route and a JWT on another, add the integration's [opaque token record](#opaque-integration-tokens) alongside your [JWT settings](#jwt) under `transport.http.token`.

```yaml
transport:
  access:
    policy: file:./config/rbac.csv
  http:
    token:
      jwt:
        iss: my-service
        exp: 1h
        key: active
        keys:
          active:
            public: file:/keys/ed25519.pub
      opaque:
        tokens:
          - id: reports
            subject: service:reports
            hash: file:/etc/secrets/reports-token-hash
```

Add the [grants](#access-control-casbin) below to `config/rbac.csv`. Pair one credential kind with a named permission. Omit both for public routes.

Use `http.WithRouteAuth(kind, permission)` for REST and HTTP RPC, `mvc.WithRouteAuth(kind, permission)` for MVC views and `mvc.WithStaticAuth(kind, permission)` for static files and asset bundles. These options and gRPC method policies share `auth.Kind` from `github.com/alexfalkowski/go-service/v4/transport/auth`.

| Route option value | Effect |
| --- | --- |
| `auth.None` (zero value) | Skip transport token verification and Casbin. |
| `auth.Opaque` | Require a registered opaque token and a Casbin grant. |
| `auth.JWT` | Require a JWT and a Casbin grant. |
| `auth.Paseto` | Require a PASETO token and a Casbin grant. |
| `auth.Session` | Require a [browser session](#browser-sessions) and a Casbin grant. HTTP only. |

Add `signal.Register(registerRoutes)` to your service module. Go-signal injects the REST and RPC servers. Your service supplies the handlers `getReport` and `listLogs`.

```go
import (
    "github.com/alexfalkowski/go-service/v4/net/http"
    "github.com/alexfalkowski/go-service/v4/net/http/rest"
    "github.com/alexfalkowski/go-service/v4/net/http/rpc"
    "github.com/alexfalkowski/go-service/v4/transport/auth"
)

func registerRoutes(restServer *rest.Server, rpcServer *rpc.Server) {
    restServer.Get("/reports/{id}", getReport, http.WithRouteAuth(auth.Opaque, "reports:read"))
    rpcServer.Route("/einblick.v1.Service/ListLogs", listLogs, http.WithRouteAuth(auth.JWT, "http:logs:read"))
}
```

These grants allow `service:reports` to fetch reports with its opaque credential and `service:logs` to list logs with a JWT.

```csv
p, service:reports, reports:read
p, service:logs, http:logs:read
```

For a bearer route, send one `Authorization: Bearer <token>` header over TLS. Redact it at proxies and in application logs. A valid JWT cannot authenticate the opaque route, and an opaque token cannot authenticate the JWT route. The server returns 401 if the selected kind is unconfigured, the request has duplicate authorization headers or the caller sends only a cookie. Malformed bearer headers return 400. There is no login redirect. After authorization, your handler can read the verified subject with `meta.UserID(ctx)`.

Each call uses only the first permission argument. The last authentication option replaces both the credential and the permission. Use `http.WithRouteAuth(auth.None)` to clear both. Unknown enum values return HTTP 401. An explicit credential takes precedence over [operation exemptions](transport.md#http-route-policy) regardless of registration order.

The route option applies only to incoming HTTP requests. Native gRPC methods and outbound clients have independent token settings.

A signed CloudEvents `POST /events` continues to require its webhook signature. Register any `GET /events` and `PUT /events` views separately.

## Selecting a token kind per gRPC method

To accept opaque credentials for `ListLogs` and require JWT for the rest of the service, configure both `jwt` and `opaque` under `transport.grpc.token`. Use the [HTTP example](#selecting-a-token-kind-per-http-route) with `grpc` in place of `http` and the hash issued for this service.

With `module.Server`, add `signal.Register(registerMethodAuth)` to your service module. Use the descriptor and full method name from your generated package, shown here as `v1`.

```go
import (
    v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
    "github.com/alexfalkowski/go-service/v4/net/grpc"
    "github.com/alexfalkowski/go-service/v4/transport/auth"
)

func registerMethodAuth(policy *grpc.MethodPolicy) {
    policy.SetServiceAuth(&v1.Service_ServiceDesc, auth.JWT, "grpc:queries")
    policy.SetAuth(v1.Service_ListLogs_FullMethodName, auth.Opaque, "grpc:logs:read")
}
```

Grant the registry subject access to the native RPC in the shared [Casbin policy](#access-control-casbin). These examples use distinct HTTP and gRPC permissions. Use the same name on both transports only when they should share grants.

```csv
p, service:reports, grpc:logs:read
```

Both setters use only the first permission argument. A method setting overrides both the service credential and permission in either order. Use `policy.SetAuth(name, auth.None)` to make a method public. The last call at each level wins. Service settings cover every unary and streaming method, including future additions to the descriptor. Omit both settings to leave a method public.

| Setting | Effect |
| --- | --- |
| `auth.None` | Override a service requirement and skip token verification and Casbin. Ordinary methods retain logging and limiting. |
| `auth.JWT`, `auth.Paseto`, `auth.Opaque` | Require the selected token and a matching gRPC grant, even on an [operation method](transport.md#grpc-method-policy). |

Send `authorization: Bearer <token>` in the RPC metadata. The server verifies once per unary call or when a stream opens, sets `meta.UserID(ctx)` before limiting, then checks access before calling the handler.

Malformed bearer metadata returns `InvalidArgument`. A missing verifier for an explicit kind or a missing, invalid, expired or wrong-kind token returns `Unauthenticated` without trying another verifier. A verified explicit token without a policy or matching grant returns `PermissionDenied`. Policy evaluation errors return `Internal`.

## Opaque integration tokens

Select `auth.Opaque` on the HTTP routes or gRPC services and methods that accept opaque credentials. Each transport verifies protected requests against its own `token.opaque.tokens` list. Include a record in both lists only if it should grant access to both transports.

Issue credentials offline in a provisioning command. With `module.Client`, inject `rng` as a `*rand.Generator` from go-service’s `crypto/rand` package. This example uses `transport/token/opaque` to issue a credential for the service `example` with the public ID `reports`.

```go
issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, "example")
bearer, digest, err := issuer.Generate("reports", rng)
if err != nil {
    return err
}
```

Give the caller `bearer`, which has the form `example_reports_<secret>`, through a secure channel. Keep the bearer value out of configuration and Git. Keep both the bearer and digest out of logs, telemetry, and errors. Use TLS wherever a bearer credential is sent. The target name must match the server's `SERVICE_NAME`, or its executable name when `SERVICE_NAME` is unset. Use characters allowed inside an [RFC 6750 bearer token](https://datatracker.ietf.org/doc/html/rfc6750#section-2.1) for the service name and ID. Choose an underscore-free ID so the verifier can locate the secret.

Each YAML, JSON, HJSON, or TOML record contains a public ID, a subject, a `hash`, and an optional expiry. Set `hash` to `file:<path>`, `env:NAME`, or the inline `digest` returned by `issuer.Generate`. The file or environment variable must contain the SHA-256 digest of the complete bearer token as 64 hexadecimal characters. The loader trims surrounding whitespace from files, including a final newline. Omit surrounding whitespace in environment variables and inline values.

Store `expires_at` in UTC as an RFC 3339 timestamp ending in `Z` so every instance uses the same deadline. The decoder may accept a timestamp without a time zone and interpret it using the host's local time.

```yaml
transport:
  http:
    token:
      opaque:
        tokens:
          - id: reports
            subject: service:reports
            hash: file:/etc/secrets/reports-token-hash
            expires_at: "2027-12-31T23:59:59Z"
  grpc:
    token:
      opaque:
        tokens:
          - id: exporter
            subject: service:exporter
            hash: env:EXPORTER_TOKEN_HASH
```

Restrict who can change these records and their hash sources. The server reads and validates each hash once at startup. The in-memory configuration then contains the resolved hashes, so keep it out of logs. Missing, unreadable, empty, or malformed hashes prevent startup. Restart every instance after changing a file or environment variable.

Every server-side `opaque` block requires its own list, `transport.grpc.token.opaque.tokens` or `transport.http.token.opaque.tokens`, even when JWT or PASETO is also configured. A client `bearer` alone cannot populate the registry. Startup rejects missing or duplicate IDs, IDs containing underscores, blank subjects, and expiries the decoder cannot parse. Use `tokens: []` to reject every opaque token on that transport.

Send `Authorization: Bearer <token>` over HTTP or set gRPC metadata `authorization` to `Bearer <token>`. For protected HTTP requests, unary RPCs, and new gRPC streams, the middleware checks the target service, digest, and expiry. Missing, invalid, or expired tokens return HTTP 401 or gRPC `Unauthenticated`. Operations retain their exemptions unless an explicit token kind overrides them.

The middleware stores the configured subject in `meta.UserID(ctx)` and uses it as the Casbin `sub`. Opaque tokens have no per-request audience. Use [access control](#access-control-casbin) to restrict which operations a subject may invoke. Handlers need no verification code. The authentication middleware only verifies tokens. Provision credentials offline. Generating a bearer never adds it to a running server's registry.

### Sending a provisioned bearer

In the outbound client's configuration, point `token.opaque.bearer` at the credential issued for the destination service. Store only the token value in the environment variable or file, without the `Bearer ` prefix.

```yaml
token:
  opaque:
    bearer: env:REPORTS_TOKEN
```

For a file source, use `file:/run/secrets/reports-token`. Validate the configured [HTTP destination](transport.md#sharing-an-http-client) before sending credentials.

In your application's client constructor, use `WithClientTokenGenerator` from `transport/http` or `transport/grpc` with the generator for that destination. Both transports read the configured bearer for each request or RPC, including when a stream opens. The generator replaces any authorization value supplied by the caller. Omit the option if your application supplies the header or metadata itself.

A missing or empty bearer fails the call before transmission. The destination service looks up the subject in its registry. The client's user ID and request audience do not change the credential.

### Rotation

To rotate a token, add a new ID and digest with the same subject, restart every instance, and deliver the new bearer token to the caller. Once the caller has switched, remove the old ID and restart every instance again. Each instance keeps the registry it loaded at startup. A token stops verifying at its expiry. Changing the service name invalidates previously issued tokens and requires issuing replacements for the new name.

## Local MVC accounts

List manually provisioned accounts under `transport.http.session.users`. Each record must contain a unique, nonblank `name` and a `password_hash` [source string](configuration.md#source-strings). Startup rejects null entries. Names are matched exactly, including whitespace. Omit `session` to disable local accounts. Bearer tokens are configured independently.

```yaml
transport:
  http:
    session:
      users:
        - name: alice
          password_hash: file:/secrets/alice-password-hash
        - name: bob
          password_hash: env:BOB_PASSWORD_HASH
```

Keep passwords and production hashes out of Git and logs. A copy of a hash allows offline password guessing.

1. Read a nonempty password securely in your offline provisioning tool. Pass its bytes to `bcrypt.NewSigner().Sign(password)` from `github.com/alexfalkowski/go-service/v4/crypto/bcrypt`. Handle the error before saving anything. The signer uses cost 10 and rejects [passwords over 72 bytes](https://pkg.go.dev/golang.org/x/crypto/bcrypt#GenerateFromPassword). Count UTF-8 bytes and never truncate input.
2. Store only the returned hash in the protected file or environment variable. Use cost 10 or higher. Use the same cost for all accounts to keep verification work comparable.
3. Restart every instance. `module.Server` resolves each hash once before binding listeners. Startup rejects unreadable sources, hashes whose cost bcrypt cannot read and costs below 10. The cost check alone cannot detect every malformed hash.

To reset a password, replace its hash. To revoke an account, remove its record. Use `users: []` to deny all logins. Restart every instance after each change. Running instances keep their previous accounts until restarted.

For password verification alone, omit `store`. Inject `*session.Config` and `*user.Verifier` from `transport/http/session` and `transport/http/session/user` into your MVC route registration function. Check `cfg.IsEnabled()` on the session config before registering the login action. When enabled, pass the verifier to the action.

For each login, call `subject, err := verifier.Verify(name, password)`. A match for `alice` returns `user:alice`. Every failure returns an empty subject and `user.ErrInvalidCredentials`. Show the same failure message for all rejected credentials. Unknown names skip bcrypt, so response times can reveal whether an account exists.

Configuring accounts alone leaves route access unchanged. To keep a user signed in across requests, enable browser sessions.

## Browser sessions

Use `module.Server` with HTTPS. Your service supplies the login page, login and logout actions, and [Casbin grants](#access-control-casbin). The HTTP transport supplies a shared `*session.Manager` from `transport/http/session` and checks routes marked `auth.Session`. It registers no login URLs or redirects.

If you call `sessions.Verify(req)` directly, it now returns the subject, CSRF proof and error. Use `subject, _, err := sessions.Verify(req)` when you only need the subject. The transport already verifies `auth.Session` routes, so their actions can skip this call.

For one process, add a bounded store to your [local accounts](#local-mvc-accounts). Both timeouts must be positive. Each valid request to a session route renews the idle timeout up to the fixed lifetime.

```yaml
transport:
  http:
    session:
      users:
        - name: alice
          password_hash: file:/secrets/alice-password-hash
      idle_timeout: 30m
      lifetime: 8h
      store:
        kind: ttlcache
        max_entries: 1024
```

Before login, a [pre-session](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html#possible-csrf-vulnerabilities-in-login-forms) holds the login form's CSRF token. It grants no access to protected routes. A successful login replaces the pre-session with an authenticated session. Only one concurrent login can do this. Login rotates the proof and the host-only `__Host-session` cookie (`Path=/`, `Secure`, `HttpOnly`, `SameSite=Lax`).

The in-memory store loses its sessions on restart. Its default limit of 1024 entries covers both kinds of session. At capacity, a new pre-session replaces the least recently used pre-session. If every slot holds an authenticated session, requests for a new pre-session return 503 until a slot opens. Existing sessions can still retrieve their proofs.

For multiple pods, replace only the `store` block below `session`. Use Redis 7 or newer for [conditional expiry](https://redis.io/docs/latest/commands/pexpireat/). Set `SESSION_REDIS_URL` to the same Redis database on every pod. Use a database or endpoint dedicated to this service's sessions. The application cache can be disabled. If it uses Redis, flushing it clears its entire selected database, including any sessions stored there.

```yaml
store:
  kind: redis
  options:
    url: env:SESSION_REDIS_URL
```

### Sign in and protect a page

Use these three snippets in the same route registration function. Inject `server *mvc.Server` and `sessions *session.Manager`. Your site supplies the actions and templates.

#### Protect the logs page

```go
viewer := []mvc.RouteOption{mvc.WithRouteAuth(auth.Session, "browser:logs"), mvc.WithSessionRedirect("/login")}
server.Get("/logs", page, viewer...)
```

Once you register the login page, anonymous visitors get a 303 to `/login`. Omit the redirect option for a plain 401. A signed-in user without a [grant](#grant-access-to-logs) gets 403.

#### Add login and logout

```go
if sessions != nil {
    public := mvc.WithRouteAuth(auth.None)
    noStore := mvc.WithRouteCacheControl("no-store")

    server.Get("/login", form, public, noStore)
    server.Post("/login", login, public, noStore, mvc.WithRouteRedirect("/logs"))
    server.Post("/logout", logout, mvc.WithRouteAuth(auth.Session, "session:logout"), mvc.WithRouteRedirect("/login"))
}
```

MVC sends a 303 to the fixed destination only after the action succeeds. Keep [login assets](transport.md#http-mvc-assets) public with `mvc.WithStaticAuth(auth.None)`.

If HTTP, local accounts or the store is disabled, `sessions` is nil. The site skips login and logout, and `/logs` stays protected with a 401. An empty `users: []` enables the form but rejects every login.

#### Protect HTMX fragments

```go
server.Put("/logs", results, viewer...)
server.Get("/logs/activity", activity, viewer...)
```

Reuse `viewer` across the page and its fragments. If several packages register these routes, move the slice into a site-owned `policy.Viewer()` function. All three routes check the same permission.

If a session expires during a refresh, HTMX gets an empty 204 with [`HX-Redirect: /login`](transport.md#sign-in-redirects). The whole window navigates to login.

### Implement the site actions

Use `res := meta.Response(ctx)` and `req := meta.Request(ctx)` from `net/http/meta`. Return errors to MVC for [failure handling](transport.md#http-mvc-errors).

| Action | Manager call | What to do on success |
| --- | --- | --- |
| `form` | `proof, err := sessions.CSRF(res, req)` | Render the proof in the login form. |
| `login` | `_, err := sessions.Login(res, req, name, password)` | Return `nil, nil, nil` so MVC redirects to `/logs`. |
| `logout` | `err := sessions.Logout(res, req)` | Return `nil, nil, err`. MVC redirects to `/login` after logout. |

After login, put the following in the shared layout’s `<head>`. MVC reuses the verified session proof without a second store lookup. Keep the [session default](transport.md#http-route-cache-control) of `no-store` on pages that need it. On public routes or responses without `no-store`, `.CSRFToken` is empty.

```html
{{with .CSRFToken}}<meta name="csrf-token" content="{{.}}">{{end}}
```

Send the current proof in `X-CSRF-Token` on login, logout and [HTMX writes](transport.md#htmx-writes). A plain HTML form cannot set this header. With same-origin `fetch`, navigate the window after a successful redirect. Keep passwords, cookies and proofs out of URLs, logs and traces.

A missing or invalid proof on a live session returns 403 without renewing it. Reload the form if the pre-session expired.

For URL-encoded forms, check `req.ParseForm()` and read credentials from `req.PostForm`. In `OnFailure`, use `errors.Is(failure.Err, user.ErrInvalidCredentials)` to show the same message for a wrong password or an unknown account.

### Grant access to logs

Give the viewer role one [Casbin grant](#access-control-casbin) for the page and its fragments. Grant logout directly so Alice can still sign out if she loses the role.

```csv
p, role:viewer, browser:logs
g, user:alice, role:viewer
p, user:alice, session:logout
```

### Limit login attempts

Set a default limiter `kind` even when you configure [per-path quotas](limiter.md#per-path-quotas). This example allows five login attempts per IP per minute before password verification. Other routes allow 100 requests per second per verified user, with one shared bucket for anonymous requests. Use `ip` only behind trusted proxies that control forwarded address headers.

```yaml
transport:
  http:
    limiter:
      kind: user-id
      tokens: 100
      interval: 1s
      paths:
        "POST /login":
          kind: ip
          tokens: 5
          interval: 1m
```

### Restarts and revocation

A Redis outage returns 503. The server never switches to local sessions during an outage.

Every pod checks the account against the password hash it loaded at startup. Changing the hash or removing the account invalidates old sessions on each updated pod. Finish rolling out the change to revoke access everywhere. An unchanged account stays signed in across application restarts while Redis retains its data. Logout applies across pods even when another request renews the session concurrently. [Asynchronous Redis replication](https://redis.io/docs/latest/operate/oss_and_stack/management/replication/) can lose an acknowledged logout during failover.

## Access control (Casbin)

Go-service embeds the [RBAC model](../transport/access/rbac.conf). At startup the HTTP and gRPC servers share one policy. Each protected request checks the verified subject against the permission chosen by the application.

```yaml
transport:
  access:
    policy: |
      p, role:viewer, browser:logs
      p, role:viewer, browser:metrics
      p, role:logs-reader, api:logs
      g, user:alice, role:viewer
      g, user:bob, role:viewer
      g, service:reports, role:logs-reader
      g, role:operator, role:viewer
```

- A `p` row grants one exact permission to a role or directly to a subject. Use permission names without commas, such as `reports:read`. Even with CSV quoting, Casbin can treat distinct grants as duplicates.
- A `g` row assigns a role. Here `role:operator` inherits the permissions of `role:viewer`.
- Keep identity and role names distinct. Casbin treats identical names as the same principal. Reserve `role:` for roles and issue subjects such as `user:alice` or `service:reports`.

Use literal text as above, `file:./config/rbac.csv` or `env:ACCESS_POLICY`. If you configure `transport.access`, its policy must resolve to nonempty content. An empty policy file or an empty `access: {}` block prevents startup. Restart each instance after changing the policy.

To start without grants, omit the entire `transport.access` block. Verified callers without a matching grant get HTTP 403 or gRPC `PermissionDenied`. Public endpoints skip Casbin.

### Migrating endpoint grants

> [!WARNING]
> These steps assume the previous allow-only model. The embedded model cannot express explicit denials. If your custom model used deny rules, determine what each caller could access after applying role inheritance and denials. Preserve exceptions with narrower roles or a custom controller. Before rollout, verify that previously denied callers still cannot access those endpoints.

1. Assign each protected [HTTP route](#selecting-a-token-kind-per-http-route) and [gRPC method or service](#selecting-a-token-kind-per-grpc-method) a nonblank permission. A missing or blank permission allows registration but denies authenticated requests with HTTP 403 or gRPC `PermissionDenied`. Public endpoints ignore the permission. Reuse a name only where every holder should have the same access, including across transports.
2. Remove `transport.access.model`. For each grant, replace the operation and trailing `invoke` with the permission name. For example, if only `GET /logs` requires `logs:page`, change `p, user:alice, http:GET /logs, invoke` to `p, user:alice, logs:page`.
3. Keep only unscoped memberships of the form `g, subject, role`. Extra fields cause startup to fail. If your old model scoped roles by tenant or operation, create a separate role for each scope and grant it only the permissions for that scope. Simply removing the scope would make the membership global.
4. Update custom controllers to implement `HasAccess(ctx context.Context, permission string) (bool, error)`. Go callers should remove uses of `access.Config.Model` and `GetModel`.
5. Roll out the new registrations and policy together. Verify that a member can call each intended endpoint and that a nonmember is denied. Casbin's string adapter can skip malformed rows, including old grants, without failing startup.

Route patterns and full RPC names still identify operations for telemetry and limiting. JWT and PASETO audiences still use the concrete HTTP method and path, such as `GET /users/123`, or the full RPC name, such as `/greet.v1.GreeterService/SayHello`.

## JWT

Select `auth.JWT` on each protected route or RPC that accepts a JWT. Configure its keys under `jwt`.

```yaml
transport:
  http:
    token:
      jwt:
        iss: my-service
        exp: 1h
        leeway: 30s
        key: active
        keys:
          active:
            public: file:/keys/ed25519.pub
            private: file:/keys/ed25519
          old:
            public: file:/keys/ed25519-old.pub
```

Important behavior:

- JWT generation signs with `jwt.key`; verification requires the token `kid` header to select an entry in `jwt.keys`.
- Verification requires the configured issuer and a non-empty expected audience matching one of the token's audiences.
- `exp` is parsed as a Go duration string; invalid values can fail fast.
- `leeway` is optional clock-skew tolerance for verification; keep it small because it extends acceptance around `iat`/`nbf` and `exp`.

> [!IMPORTANT]
> JWT generation and verification use Ed25519 key material from `jwt.keys`. Keep private key material only on services that mint tokens; verifiers only need public keys.

All token `exp` and non-zero `leeway` values are Go duration strings and must be positive whole-second durations. Values such as `1s`, `15m`, and `24h` validate; sub-second values such as `500ms` do not.

### Upgrading JWT callers

`transport/token/jwt` now exposes the [golang-jwt v5](https://github.com/golang-jwt/jwt/blob/main/MIGRATION_GUIDE.md) claims and signing method types. Update direct v4 imports and any custom implementations of those interfaces. Existing EdDSA tokens and key configuration keep the same format.

The `jwt.ValidationError` alias has been removed. Use `errors.Is` with `jwt.ErrTokenMalformed`, `jwt.ErrTokenSignatureInvalid`, or `jwt.ErrTokenUnverifiable` to classify parser and verification errors. The `token` facade still reports malformed tokens and bad signatures as `transport/token/errors.ErrInvalidMatch`.

## Paseto

Select `auth.Paseto` on each protected route or RPC that accepts a PASETO token. Configure its keys under `paseto`.

```yaml
transport:
  http:
    token:
      paseto:
        iss: my-service
        exp: 1h
        leeway: 30s
        key: active
        keys:
          active:
            public: file:/keys/ed25519.pub
            private: file:/keys/ed25519
          old:
            public: file:/keys/ed25519-old.pub
```

> [!NOTE]
> The PASETO implementation issues **v4 public** tokens. Generation signs with `paseto.key`, writes that id as footer `kid`, and verification selects the public key from `paseto.keys`. `paseto.leeway` is optional clock-skew tolerance for verification.
