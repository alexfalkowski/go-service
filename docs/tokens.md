# 🎫 Tokens and access control

[← Back to README](../README.md)

> [!WARNING]
> **Endpoints are public by default.** Adding credentials or a policy file alone leaves endpoints public. Review every HTTP route, MVC asset and gRPC service, including internal RPCs.

With `module.Server`, protect an endpoint in three steps.

1. Configure [JWT](#jwt), [PASETO](#paseto) or [opaque tokens](#opaque-integration-tokens) under `transport.http.token` or `transport.grpc.token`. For browser sign-in, configure [local accounts](#local-mvc-accounts) and a [session store](#browser-sessions) under `transport.http.session`.
2. Choose a credential and name a permission when you register the [HTTP route](#selecting-a-token-kind-per-http-route) or [gRPC method](#selecting-a-token-kind-per-grpc-method). A gRPC service policy covers methods without an override.
3. [Grant that permission](#access-control-casbin) to the intended users or services. Check that an authorized request succeeds and that a verified user without the grant gets HTTP 403 or gRPC `PermissionDenied`.

The server checks credentials and permissions before running your handler. Read the verified identity with `meta.UserID(ctx)` from the root `meta` package.

**Upgrading an existing service?** Remove `token.kind` from server and client configuration. Replace the former default with explicit requirements on protected endpoints. Use [`transport/auth`](transport.md#migrating-transport-imports) for credential kinds and [migrate your grants](#migrating-endpoint-grants) in the same rollout.

## Authenticate outbound requests

Choose credentials separately for each destination. Register your application's client with `signal.Constructor` alongside `module.Server` or `module.Client`. In that constructor, use `http.WithClientTokenGenerator` or `grpc.WithClientTokenGenerator` with the injected `env.UserID` and the token generator for the destination. Omit the option for a public destination.

If your client constructor used the shared or transport-specific `token.NewToken`, use the generator from `jwt`, `paseto` or `opaque` directly. All three implement `token.Generator` and `token.Verifier`. Generation returns bytes and verification accepts bytes.

For JWT and PASETO, the default subject for `SERVICE_NAME=reports` is `service:reports`. Set `SERVICE_USER_ID` to override the entire subject. Use `SERVICE_ID` to identify an instance in telemetry. For [opaque tokens](#sending-a-provisioned-bearer), the receiving service assigns the subject.

> [!IMPORTANT]
> Before upgrading clients that used the old default, review grants and role memberships for both `reports` and `service:reports`. Grant the new subject the intended access before switching clients. To keep the old subject during migration, set `SERVICE_USER_ID=reports`.

## Selecting a token kind per HTTP route

To accept an opaque token from a reporting integration on one route and a JWT on another, configure the [opaque token registry](#opaque-integration-tokens) alongside your [JWT settings](#jwt) under `transport.http.token`.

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
        registry:
          kind: csv
          source: file:/secrets/http-tokens.csv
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

Send one `Authorization: Bearer <token>` header over TLS. Redact it at proxies and in application logs. The example requires an opaque token for reports and a JWT for logs. A session cookie cannot replace either credential.

| HTTP response | What to check |
| --- | --- |
| 400 | Check the bearer header format. |
| 401 with `WWW-Authenticate: Bearer` | Check for missing, duplicate, expired or wrong-kind credentials and confirm the selected kind is configured. |
| 403 | Check the endpoint permission and the subject's grants. |
| 404 or 405 | Check the [route and HTTP method](transport.md#http-route-misses). |
| 500 during authorization | Check service logs for policy evaluation errors. |

Supply one permission per route. If you apply several authentication options, the last one sets both the credential and permission. Use `http.WithRouteAuth(auth.None)` to clear an earlier requirement. An explicit credential takes precedence over [operation exemptions](transport.md#http-route-policy).

The route option applies only to incoming HTTP requests. Native gRPC methods and outbound clients have independent token settings.

A signed CloudEvents `POST /events` continues to require its webhook signature. Register any `GET /events` and `PUT /events` views separately.

## Selecting a token kind per gRPC method

To accept opaque credentials for `ListLogs` and require JWT for the rest of the service, configure both `jwt` and `opaque` under `transport.grpc.token`. Use the [HTTP example](#selecting-a-token-kind-per-http-route) with `grpc` in place of `http` and a registry for the integrations that need gRPC access.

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

Supply one permission per service or method. A method override wins regardless of registration order. Use `policy.SetAuth(name, auth.None)` to make one method public. A service policy covers every unary and streaming method, including future additions. If you set the same policy twice, the last setting wins.

| Setting | Effect |
| --- | --- |
| `auth.None` | Override a service requirement and skip token verification and Casbin. Ordinary methods retain logging and limiting. |
| `auth.JWT`, `auth.Paseto`, `auth.Opaque` | Require the selected token and a matching gRPC grant, even on an [operation method](transport.md#grpc-method-policy). |

Send `authorization: Bearer <token>` in the RPC metadata. For a stream, supply a valid token when you open it. Use `meta.UserID(ctx)` in your handler to identify the authenticated user or service.

| gRPC status | What to check |
| --- | --- |
| `InvalidArgument` | Check the format of the authorization metadata. |
| `Unauthenticated` | Check that the token is present, valid and unexpired. Confirm that its kind matches the method policy and is configured on the gRPC server. |
| `PermissionDenied` | Check the subject's grant for the method's permission. |
| `Internal` during authorization | Check service logs for policy evaluation errors. |

## Opaque integration tokens

Select `auth.Opaque` on the HTTP routes or gRPC services and methods that accept opaque credentials. Configure a separate CSV registry under each transport's `token.opaque.registry`. Include a record in both registries only if that integration needs both transports.

### Provision a credential

Provision the credential offline for the target service and give each integration a unique public ID. The target must match the server's `SERVICE_NAME` or, when unset, its executable name.

If you use InfraOps, run `make build-secrets` from the InfraOps repository root. Choose a new file outside the repository. The CLI refuses to overwrite an existing file.

```sh
mkdir -p -m 700 "$HOME/keys"
./secrets generate opaque -service example -id reports -out "$HOME/keys/reports.json"
```

The CLI writes JSON with `bearer` and `hash` fields. It accepts letters, digits, dots and hyphens in the service name and ID. Each must start with a letter or digit.

If you use another provisioning tool, use [bearer-compatible characters](https://datatracker.ietf.org/doc/html/rfc6750#section-2.1) and keep underscores out of the ID. The bearer for this example has the form `example_reports_<secret>`. Encode 32 fresh random bytes as unpadded URL-safe Base64 for the secret.

Store the two outputs separately.

| Value | Where it goes |
| --- | --- |
| Complete bearer token | Deliver it securely to the [outbound client](#sending-a-provisioned-bearer). Keep it out of service configuration and Git. |
| SHA-256 digest of the complete bearer, in 64 hexadecimal characters | Write the digest in the server registry's `hash` column. |

Keep both values out of logs, traces and errors. Use TLS for every request. Restrict access to the registry and keep it out of Git and web-accessible directories.

### Register the integration

Assign a subject to each ID and [grant it the permissions](#access-control-casbin) the integration needs. This example reads the HTTP registry from a file and the gRPC registry from an environment variable.

```yaml
transport:
  http:
    token:
      opaque:
        registry:
          kind: csv
          source: file:/secrets/http-tokens.csv
  grpc:
    token:
      opaque:
        registry:
          kind: csv
          source: env:GRPC_TOKENS
```

Write the following CSV to `/secrets/http-tokens.csv`, replacing `<reports-digest>` with the 64 hexadecimal characters from provisioning. Use the exact header shown. Set an optional expiry as an RFC 3339 UTC timestamp ending in `Z`.

```csv
id,subject,hash,expires_at
reports,service:reports,<reports-digest>,2027-12-31T23:59:59Z
```

Set `GRPC_TOKENS` to the complete CSV below with the exporter's digest. Keep the trailing comma when there is no expiry.

```csv
id,subject,hash,expires_at
exporter,service:exporter,<exporter-digest>,
```

The last row for each ID wins. A missing or malformed digest leaves that ID unable to authenticate, even if an earlier row had a valid digest. An empty file, an explicitly empty variable or a header alone denies every opaque credential on that transport.

An unreadable file, unset variable, malformed CSV, incorrect header, blank ID or subject, or invalid expiry prevents startup before either listener opens.

**Restart every instance after changing a registry.** Send the bearer in the HTTP `Authorization` header or gRPC `authorization` metadata. Check that the intended endpoint accepts it and that an unregistered or expired credential returns HTTP 401 or gRPC `Unauthenticated`. The server checks the token when each RPC or stream starts. Opaque tokens have no per-request audience, so use separate permissions to restrict access within a service.

### Migrate inline registries

Deploy the CSV sources and updated configuration with the new binary. Inline `tokens` lists are no longer accepted.

1. For each transport, copy each ID, subject and expiry into its own registry. Convert timestamps to UTC while preserving the expiry instant. Replace `tokens: []` with an empty registry.
2. Resolve each old `hash` reference and copy the digest itself into the CSV. Keep the service name and digests unchanged so clients can keep their existing bearers.
3. Replace each `tokens` list with a `registry` block containing `kind: csv` and a `file:` or `env:` source as shown above. Leave client `opaque.bearer` settings unchanged. Verify access on each transport after restarting.

### Sending a provisioned bearer

In the outbound client's configuration, point `token.opaque.bearer` at the credential issued for the destination service. Store only the token value in the environment variable or file, without the `Bearer ` prefix.

```yaml
token:
  opaque:
    bearer: env:REPORTS_TOKEN
```

For a file source, use `file:/run/secrets/reports-token`. Validate the configured [HTTP destination](transport.md#sharing-an-http-client) before sending credentials.

Use the [outbound authentication settings](#authenticate-outbound-requests) for that destination. The client reads the bearer for each HTTP request, unary RPC or new stream. A missing or empty bearer stops the call before transmission. The configured credential replaces any authorization value you supply on the request. If your application sets the header or metadata itself, omit `WithClientTokenGenerator`.

### Rotation

1. Add a new ID and digest with the same subject. Restart every instance of the receiving service.
2. Deliver the new bearer token to the integration. Confirm it can still access the intended endpoints.
3. Remove the old ID and restart every instance again. Check that the old bearer is rejected.

An expired token stops working even without a restart. If you rename the receiving service, issue replacement tokens for the new name.

## Local MVC accounts

Use [htpasswd](https://httpd.apache.org/docs/2.4/programs/htpasswd.html) to manage local sign-ins without editing service configuration for each account. Configure one bcrypt account list. Omit `session` to disable local sign-ins. Bearer authentication is independent.

```yaml
transport:
  http:
    session:
      users:
        kind: htpasswd
        source: file:/secrets/users.htpasswd
```

You can also set `source: env:SESSION_USERS` and supply the complete list in that variable. An unreadable file or unset variable prevents startup. An empty file or explicitly empty variable denies every login. Keep hashes out of Git, logs and web-accessible directories.

### Migrate existing accounts

Replace the array under `transport.http.session.users` with the settings above. Resolve each old `password_hash` reference and write one `name:bcrypt-hash` line per account. Replace `users: []` with an empty file. Deploy the source and configuration together with the service upgrade.

To preserve existing Redis sessions, copy names and hashes exactly and use LF line endings. Avoid colons and line breaks in names. [File sources](configuration.md#source-strings) trim outer whitespace, including leading spaces in the first name. Environment variables preserve whitespace.

### Add, reset or revoke an account

Use bcrypt with a cost of at least 10 for every account. **Check the format and cost when provisioning.** A successful startup does not guarantee that a password hash is usable.

Run the first command **only when creating a new file**. The `-c` flag truncates an existing file. The second command adds Bob or resets his password. When prompted, enter a nonempty password of at most [72 UTF-8 bytes](https://pkg.go.dev/golang.org/x/crypto/bcrypt#GenerateFromPassword).

```sh
htpasswd -cB -C 10 /secrets/users.htpasswd alice
htpasswd -B -C 10 /secrets/users.htpasswd bob
```

Use the same cost for all accounts. Keep one record per name. Lines without a colon are ignored and the last entry for a duplicate name wins, even if the hash is unusable.

To revoke Bob's access, run `htpasswd -D /secrets/users.htpasswd bob`. Delete the record completely. Prefixing a name with `#` creates a different login that still accepts the same password.

**Restart every instance after changing accounts.** After a reset or removal, verify that the old credentials and sessions no longer work on any instance. See [restarts and revocation](#restarts-and-revocation).

### Check a password without keeping a session

Omit `store` and request `*session.Config` and `*user.Verifier` in your MVC route registration function. Import them from `transport/http/session` and `transport/http/session/user`. Register the login action only when `cfg.IsEnabled()` is true.

In the action, use `subject, err := verifier.Verify(name, password)`. Alice's successful login gives you `user:alice`. Show the same message for every `user.ErrInvalidCredentials` failure. Response times can still reveal whether an account exists.

A password check alone leaves other routes public unless you protect them. To keep a user signed in across requests, enable browser sessions.

## Browser sessions

Use `module.Server` with HTTPS. Request `*session.Manager` from `transport/http/session` when registering your MVC routes. Supply the login page, login and logout actions, and [Casbin grants](#access-control-casbin). Mark protected routes with `auth.Session` so the server checks the session and permission before your action runs.

For one process, add a bounded store to your [local accounts](#local-mvc-accounts). Both timeouts must be positive. Each valid request to a session route renews the idle timeout up to the fixed lifetime.

```yaml
transport:
  http:
    session:
      users:
        kind: htpasswd
        source: file:/secrets/users.htpasswd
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

If HTTP, local accounts or the store is disabled, `sessions` is nil. The site skips login and logout, and `/logs` stays protected with a 401. An empty htpasswd file enables the form but rejects every login.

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

After login, put the following in the shared layout’s `<head>`. Keep the [session default](transport.md#http-route-cache-control) of `no-store` on pages that need it. On public routes or responses without `no-store`, `.CSRFToken` is empty.

```html
{{with .CSRFToken}}<meta name="csrf-token" content="{{.}}">{{end}}
```

Send the current proof in `X-CSRF-Token` on login, logout and [HTMX writes](transport.md#htmx-writes). A plain HTML form cannot set this header. With same-origin `fetch`, navigate the window after a successful redirect. Keep passwords, cookies and proofs out of URLs, logs and traces.

A missing or invalid proof on a live session returns 403 without renewing it. Reload the form if the pre-session expired.

For URL-encoded forms, check `req.ParseForm()` and read credentials from `req.PostForm`. In `OnFailure`, use `errors.Is(failure.Err, user.ErrInvalidCredentials)` to show the same message for a wrong password or an unknown account.

### Grant access to logs

Give the viewer role one [Casbin grant](#access-control-casbin) for the page and its fragments. Grant logout to Alice so she can still sign out if she loses the role.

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

Use one policy for HTTP and gRPC. Give each protected endpoint a permission name, then grant that permission to the users, services or roles that need it. In this example, Alice and Bob can view logs and metrics in the browser. The reports service can read logs through the API.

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

- A `p` row grants one exact permission to a role or a subject. Use permission names without commas, such as `reports:read`. Even with CSV quoting, Casbin can treat distinct grants as duplicates.
- A `g` row assigns a role. Here `role:operator` inherits the permissions of `role:viewer`.
- Keep identity and role names distinct. Casbin treats identical names as the same principal. Reserve `role:` for roles and issue subjects such as `user:alice` or `service:reports`.

Use literal text as above, `file:./config/rbac.csv` or `env:ACCESS_POLICY`. If you configure `transport.access`, its policy must resolve to nonempty content. An empty policy file or an empty `access: {}` block prevents startup. Restart each instance after changing the policy.

To start without grants, omit the entire `transport.access` block. Authenticated users and services without a matching grant get HTTP 403 or gRPC `PermissionDenied`. Public endpoints skip Casbin.

### Migrating endpoint grants

> [!WARNING]
> These steps assume the previous allow-only model. The embedded model cannot express explicit denials. If your custom model used deny rules, determine what each user or service could access after applying role inheritance and denials. Preserve exceptions with narrower roles or a custom controller. Before rollout, verify that those endpoints still reject the same users and services.

1. Assign each protected [HTTP route](#selecting-a-token-kind-per-http-route) and [gRPC method or service](#selecting-a-token-kind-per-grpc-method) a nonblank permission. A missing or blank permission allows registration but denies authenticated requests with HTTP 403 or gRPC `PermissionDenied`. Public endpoints ignore the permission. Reuse a name only where every holder should have the same access, including across transports.
2. Remove `transport.access.model`. For each grant, replace the operation and trailing `invoke` with the permission name. For example, if only `GET /logs` requires `logs:page`, change `p, user:alice, http:GET /logs, invoke` to `p, user:alice, logs:page`.
3. Keep only unscoped memberships of the form `g, subject, role`. Extra fields cause startup to fail. If your old model scoped roles by tenant or operation, create a separate role for each scope and grant it only the permissions for that scope. Simply removing the scope would make the membership global.
4. Roll out the new registrations and policy together. Verify that a member can call each intended endpoint and that a nonmember is denied. Check your policy file before deployment because malformed rows, including old grants, may be skipped without failing startup.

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

Keep the Ed25519 private key only on services that issue tokens. Set `jwt.key` to the active key ID. Services that accept tokens need the matching public key under `jwt.keys` for every `kid` still in use. When rotating keys, distribute the new public key before switching signers. Keep the old public key until tokens signed with it expire.

Check that the issuer matches `iss` and that the audience matches the HTTP method and path or full RPC name. Existing EdDSA tokens and key settings retain their format.

Use positive whole-second durations such as `15m` or `1h` for `exp` and any nonzero `leeway`. Keep clock-skew tolerance small because it extends the time a token may be accepted.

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

Use **v4 public** tokens. Set `paseto.key` to the active signing key ID and distribute the corresponding public key under `paseto.keys` before issuing tokens. Keep the old public key until outstanding tokens expire. Use `leeway` only to allow for clock skew.
