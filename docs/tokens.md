# 🎫 Tokens

[← Back to README](../README.md)

Set `transport.http.token.kind` and `transport.grpc.token.kind` independently to `jwt`, `paseto` or `opaque`. With `module.Server`, the framework verifies incoming credentials before your handler runs.

For all three kinds, the HTTP server checks tokens and access policy on matched protected routes. If token verification fails or the access check finds no verified user ID, the server returns HTTP 401 with `WWW-Authenticate: Bearer`. A missing policy or a denied grant returns HTTP 403 without a challenge. Policy evaluation errors return HTTP 500. [HTTP route misses](transport.md#http-route-misses) keep the router's 404 or 405 response without requiring a token.

## Upgrading Go token constructors

If you call `NewToken` in `token`, `transport/http/token` or `transport/grpc/token` directly, pass a `token.Kind` after the config. Import `github.com/alexfalkowski/go-service/v3/token` for the kind constants. The standard modules supply this argument for you.

To keep using the configured default, resolve `cfg.Kind` with `kind, ok := token.ParseKind(cfg.Kind)` and handle an unknown name when `ok` is false. Then call `token.NewToken(cfg, kind, fs, gen, name)`. If you already know the kind, pass it directly. For example, `token.NewToken(cfg, token.Opaque, fs, gen, name)` uses `cfg.Opaque` and leaves the default unchanged.

`token.Inherit` and `token.None` are routing policies. Passing either to `NewToken` returns `nil`.

## Selecting a token kind per HTTP route

To accept an opaque token from a reporting integration while keeping JWT as the default, add the integration's [opaque token record](#opaque-integration-tokens) alongside your [JWT settings](#jwt) under `transport.http.token`.

```yaml
transport:
  access:
    model: file:./config/rbac.conf
    policy: file:./config/rbac.csv
  http:
    token:
      kind: jwt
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

Use the [Casbin model](#access-control-casbin) in `config/rbac.conf` and add the grants below to `config/rbac.csv`. Each route accepts one token kind. Routes without an authentication option keep the JWT default.

Use `http.WithRouteAuth` for REST and HTTP RPC, `mvc.WithRouteAuth` for MVC views and `mvc.WithStaticAuth` for static files and asset bundles. These options and gRPC method policies share `token.Kind` from `github.com/alexfalkowski/go-service/v3/token`.

| Route option value | Effect |
| --- | --- |
| `token.Inherit` (zero value) | Use the transport policy, just as when the option is omitted. |
| `token.None` | Skip transport token verification and Casbin. |
| `token.Opaque` | Require a registered opaque token and a Casbin grant. |
| `token.JWT` | Require a JWT and a Casbin grant. |
| `token.Paseto` | Require a PASETO token and a Casbin grant. |

Add `signal.Register(registerRoutes)` to your service module. Go-signal injects the REST and RPC servers. Your service supplies the handlers `getReport` and `listLogs`.

```go
import (
    "github.com/alexfalkowski/go-service/v3/net/http"
    "github.com/alexfalkowski/go-service/v3/net/http/rest"
    "github.com/alexfalkowski/go-service/v3/net/http/rpc"
    "github.com/alexfalkowski/go-service/v3/token"
)

func registerRoutes(restServer *rest.Server, rpcServer *rpc.Server) {
    restServer.Get("/reports/{id}", getReport, http.WithRouteAuth(token.Opaque))
    rpcServer.Route("/einblick.v1.Service/ListLogs", listLogs, http.WithRouteAuth(token.Opaque))
}
```

With the RBAC model below, these grants allow the registry subject `service:reports` to invoke both routes.

```csv
p, role:api-reader, http:GET /reports/{id}, invoke
p, role:api-reader, http:POST /einblick.v1.Service/ListLogs, invoke
g, service:reports, role:api-reader
```

Send one `Authorization: Bearer <token>` header over TLS. Redact it at proxies and in application logs. Both routes above reject a JWT even if it is valid on other routes. The server returns 401 if the selected kind is unconfigured, the request has duplicate authorization headers or the caller sends only a cookie. Malformed bearer headers return 400. There is no login redirect. After authorization, your handler can read the verified subject with `meta.UserID(ctx)`.

The last authentication option wins. For example, passing `http.WithRouteAuth(token.Inherit)` after `http.WithRouteAuth(token.None)` restores the configured transport policy. Unknown enum values return HTTP 401. A specific token kind takes precedence over [operation exemptions](transport.md#http-route-policy) regardless of registration order.

The route option applies only to incoming HTTP requests. Native gRPC methods and outbound clients have independent token settings.

A signed CloudEvents `POST /events` continues to require its webhook signature. Register any `GET /events` and `PUT /events` views separately.

## Selecting a token kind per gRPC method

To accept opaque credentials for `ListLogs` and require JWT for the rest of the service, configure both `jwt` and `opaque` under `transport.grpc.token`. Use the [HTTP example](#selecting-a-token-kind-per-http-route) with `grpc` in place of `http` and the hash issued for this service. Keep `kind: jwt` as the transport default.

With `module.Server`, add `signal.Register(registerMethodAuth)` to your service module. Use the descriptor and full method name from your generated package, shown here as `v1`.

```go
import (
    v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
    "github.com/alexfalkowski/go-service/v3/net/grpc"
    "github.com/alexfalkowski/go-service/v3/token"
)

func registerMethodAuth(policy *grpc.MethodPolicy) {
    policy.SetServiceAuth(&v1.Service_ServiceDesc, token.JWT)
    policy.SetAuth(v1.Service_ListLogs_FullMethodName, token.Opaque)
}
```

Grant the registry subject access to the native RPC in the shared [Casbin policy](#access-control-casbin). The HTTP grant for the same query does not cover gRPC.

```csv
p, service:reports, grpc:/einblick.v1.Service/ListLogs, invoke
```

A method setting wins over the service setting in either order. The last call at each level wins. Service settings cover unary and streaming methods.

| Setting | Effect |
| --- | --- |
| `token.Inherit` (zero value) | Restore the transport default, even on a method with a different service setting. Without `transport.access`, a valid default token is sufficient. |
| `token.None` | Skip token verification and Casbin. Ordinary methods retain logging and limiting. |
| `token.JWT`, `token.Paseto`, `token.Opaque` | Require the selected token and a matching gRPC grant, even on an [operation method](transport.md#grpc-method-policy). |

Send `authorization: Bearer <token>` in the RPC metadata. The server verifies once per unary call or when a stream opens, sets `meta.UserID(ctx)` before limiting, then checks access before calling the handler. Outbound token generation is unchanged.

Malformed bearer metadata returns `InvalidArgument`. A missing verifier for an explicit kind or a missing, invalid, expired or wrong-kind token returns `Unauthenticated` without trying another verifier. A verified explicit token without a policy or matching grant returns `PermissionDenied`. Policy evaluation errors return `Internal`.

## Opaque integration tokens

To use opaque tokens by default, set `kind: opaque` under `transport.http.token`, `transport.grpc.token`, or both. Each transport verifies protected requests against its own `token.opaque.tokens` list. Include a record in both lists only if it should grant access to both transports.

Issue credentials offline in a provisioning command. With `module.Client`, inject `rng` as a `*rand.Generator` from go-service’s `crypto/rand` package. This example uses `token/opaque` to issue a credential for the service `example` with the public ID `reports`.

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
      kind: opaque
      opaque:
        tokens:
          - id: reports
            subject: service:reports
            hash: file:/etc/secrets/reports-token-hash
            expires_at: "2027-12-31T23:59:59Z"
  grpc:
    token:
      kind: opaque
      opaque:
        tokens:
          - id: exporter
            subject: service:exporter
            hash: env:EXPORTER_TOKEN_HASH
```

Restrict who can change these records and their hash sources. The server reads and validates each hash once at startup. The in-memory configuration then contains the resolved hashes, so keep it out of logs. Missing, unreadable, empty, or malformed hashes prevent startup. Restart every instance after changing a file or environment variable.

Every server-side `opaque` block requires its own list, `transport.grpc.token.opaque.tokens` or `transport.http.token.opaque.tokens`, even when JWT or PASETO is the default. A client `bearer` alone cannot populate the registry. Startup rejects missing or duplicate IDs, IDs containing underscores, blank subjects, and expiries the decoder cannot parse. Use `tokens: []` to reject every opaque token on that transport.

Send `Authorization: Bearer <token>` over HTTP or set gRPC metadata `authorization` to `Bearer <token>`. For protected HTTP requests, unary RPCs, and new gRPC streams, the middleware checks the target service, digest, and expiry. Missing, invalid, or expired tokens return HTTP 401 or gRPC `Unauthenticated`. Operations retain their exemptions unless an explicit token kind overrides them.

The middleware stores the configured subject in `meta.UserID(ctx)` and uses it as the Casbin `sub` when access control is enabled. Opaque tokens have no per-request audience. Use [access control](#access-control-casbin) to restrict which operations a subject may invoke. Handlers need no verification code. The authentication middleware only verifies tokens. Provision credentials offline. Generating a bearer never adds it to a running server's registry.

### Sending a provisioned bearer

In the outbound client's configuration, point `token.opaque.bearer` at the credential issued for the destination service. Store only the token value in the environment variable or file, without the `Bearer ` prefix.

```yaml
token:
  kind: opaque
  opaque:
    bearer: env:REPORTS_TOKEN
```

For a file source, use `file:/run/secrets/reports-token`. Validate the configured [HTTP destination](transport.md#sharing-an-http-client) before sending credentials.

In your application's client constructor, use `WithClientTokenGenerator` from `transport/http` or `transport/grpc` with the generator for that destination. Both transports read the configured bearer for each request or RPC, including when a stream opens. The generator replaces any authorization value supplied by the caller. Omit the option if your application supplies the header or metadata itself.

A missing or empty bearer fails the call before transmission. The destination service looks up the subject in its registry. The client's user ID and request audience do not change the credential.

### Rotation

To rotate a token, add a new ID and digest with the same subject, restart every instance, and deliver the new bearer token to the caller. Once the caller has switched, remove the old ID and restart every instance again. Each instance keeps the registry it loaded at startup. A token stops verifying at its expiry. Changing the service name invalidates previously issued tokens and requires issuing replacements for the new name.

## Access control (Casbin)

Access control is configured once at the transport level and shared by all enabled HTTP and gRPC server stacks:

```yaml
transport:
  access:
    model: file:./config/rbac.conf
    policy: file:./config/rbac.csv
```

> [!IMPORTANT]
> Before upgrading a service that relied on HTTP token verification alone, add a model, policy and grants for each protected operation. All three HTTP token kinds now require an access grant, including the default kind. Without a policy, a valid token returns 403.

Configuring `access` enables checks on **every** protected HTTP route and native gRPC method, including internal methods. A caller must have a verified identity and a matching grant for each operation. HTTP grants do not cover native gRPC calls. Operations without an explicit token requirement and routes or methods marked unauthenticated retain their exemptions. With neither token nor access configuration, ordinary routes keep their existing behavior. An explicit HTTP or gRPC token requirement still rejects requests without a verifier.

The model is based on Casbin RBAC: <https://github.com/casbin/casbin/blob/master/examples/rbac_model.conf>

Example `rbac.conf`:

```ini
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj && r.act == p.act
```

Policies use the verified user id as `sub`, `meta.TransportServiceMethod` as `obj`, and `invoke` as `act`. Example `rbac.csv`:

```csv
p, reader, http:GET /users/{id}, invoke
p, writer, http:POST /users, invoke
p, greeter, grpc:/greet.v1.GreeterService/SayHello, invoke
g, frontend, reader
g, admin, reader
g, admin, writer
g, billing-service, greeter
```

The `p` rows define permissions and must match the model's `p = sub, obj, act` shape, so they include `invoke`. The `g` rows define role membership and match `g = _, _`, so they only contain `subject, role`.

> [!WARNING]
> Casbin's string policy adapter can skip malformed policy rows without failing startup. Validate policy files before deployment; a successful startup does not prove that every configured row was loaded.

HTTP access policies use the matched route pattern when available, such as `http:GET /users/{id}`. JWT and PASETO audiences use the concrete method and path, such as `GET /users/123`. For gRPC, the policy object includes the transport prefix, such as `grpc:/greet.v1.GreeterService/SayHello`. The JWT or PASETO audience is the full method name, such as `/greet.v1.GreeterService/SayHello`.

> [!NOTE]
> `access.model` and `access.policy` are resolved through `os.FS.ReadSource`; use `file:` for files, `env:` for environment-provided content, or literal content.
>
> HTTP and gRPC enforce the configured Casbin policy before your handlers run. Use `meta.UserID(ctx)` to read the verified user ID.

## JWT

JWT config:

```yaml
transport:
  http:
    token:
      kind: jwt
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

`token/jwt` now exposes the [golang-jwt v5](https://github.com/golang-jwt/jwt/blob/main/MIGRATION_GUIDE.md) claims and signing method types. Update direct v4 imports and any custom implementations of those interfaces. Existing EdDSA tokens and key configuration keep the same format.

The `jwt.ValidationError` alias has been removed. Use `errors.Is` with `jwt.ErrTokenMalformed`, `jwt.ErrTokenSignatureInvalid`, or `jwt.ErrTokenUnverifiable` to classify parser and verification errors. The `token` facade still reports malformed tokens and bad signatures as `token/errors.ErrInvalidMatch`.

## Paseto

Paseto config:

```yaml
transport:
  http:
    token:
      kind: paseto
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
