# 🎫 Tokens

[← Back to README](../README.md)

Token configuration is rooted at `token.Config`, usually nested under transport config as `transport.http.token` and/or `transport.grpc.token` (via the shared server-side transport config).

Supported token `kind` values:

- `jwt`
- `paseto`
- `opaque`

For all three kinds, the HTTP server checks tokens and access policy on
matched protected routes. If token verification fails or the access check
finds no verified user ID, the server returns HTTP 401 with
`WWW-Authenticate: Bearer`. A policy denial returns HTTP 403 without a challenge.
[HTTP route misses](transport.md#http-route-misses) keep the router's 404 or 405
response without requiring a token.

## Opaque integration tokens

Set `kind: opaque` under `transport.http.token`, `transport.grpc.token`, or both.
Each transport verifies protected requests against its own `token.opaque.tokens`
list. Include a record in both lists only if it should grant access to both
transports.

Use `token/opaque` to provision a reusable credential for an integration.
An offline Go tool can issue a token for the service `example` and the public
token ID `reports`.

```go
issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, "example")
rng := rand.NewGenerator(rand.NewReader()) // go-service/v3/crypto/rand
bearer, digest, err := issuer.Generate("reports", rng)
```

Give the caller `bearer`, which has the form `example_reports_<secret>`, through
a secure channel. Keep the bearer value out of configuration and Git. Keep
both the bearer and digest out of logs, telemetry, and errors. Use TLS
wherever a bearer credential is sent. The target name
must match the server's `SERVICE_NAME`, or its executable name when `SERVICE_NAME` is unset. Use characters allowed inside an
[RFC 6750 bearer token](https://datatracker.ietf.org/doc/html/rfc6750#section-2.1)
for the service name and ID. Choose an underscore-free ID so the verifier can
locate the secret.

Each YAML, JSON, HJSON, or TOML record contains a public ID, a subject, a
`hash`, and an optional expiry. Set `hash` to `file:<path>`, `env:NAME`, or the
inline `digest` returned by `issuer.Generate`. The file or environment variable
must contain the SHA-256 digest of the complete bearer token as 64 hexadecimal
characters. The loader trims surrounding whitespace from files, including a
final newline. Omit surrounding whitespace in environment variables and inline
values.

Store `expires_at` in UTC as an RFC 3339 timestamp ending in `Z` so every
instance uses the same deadline. The decoder may accept a timestamp without
a time zone and interpret it using the host's local time.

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

Restrict who can change these records and their hash sources. The server reads
and validates each hash once at startup. The in-memory configuration then
contains the resolved hashes, so keep it out of logs. Missing, unreadable,
empty, or malformed hashes prevent startup. Restart every instance after
changing a file or environment variable.

Selecting `opaque` requires a `tokens` list on the server. Startup rejects
missing or duplicate IDs, IDs containing underscores, blank subjects, and
expiries the decoder cannot parse. Use `tokens: []` to reject every token.

Send `Authorization: Bearer <token>` over HTTP or set gRPC metadata
`authorization` to `Bearer <token>`. For protected HTTP requests, unary RPCs,
and new gRPC streams, the middleware checks the target service, digest, and
expiry. Missing, invalid, or expired tokens return HTTP 401 or gRPC
`Unauthenticated`. Registered operations and routes or methods marked
unauthenticated retain their exemptions.

The middleware stores the configured subject in `meta.UserID(ctx)` and uses it
as the Casbin `sub` when access control is enabled. Opaque tokens have no
per-request audience. Use [access control](#access-control-casbin) to restrict
which operations a subject may invoke. Handlers need no verification code.
The authentication middleware only verifies tokens. Provision credentials
offline. Generating a bearer never adds it to a running server's registry.

### Sending a provisioned bearer

In the outbound client's configuration, point `token.opaque.bearer` at the
credential issued for the destination service. Store only the token value in
the environment variable or file, without the `Bearer ` prefix.

```yaml
token:
  kind: opaque
  opaque:
    bearer: env:REPORTS_TOKEN
```

For a file source, use `file:/run/secrets/reports-token`. Pass the configured
generator to `WithClientTokenGenerator` when constructing the client. For
example, with `cfg` of type `*client.Config` and `fs` of type `*os.FS`:

```go
// http, httptoken and breaker refer to transport/http, transport/http/token
// and transport/http/breaker.
tkn := httptoken.NewToken(httptoken.TokenParams{Config: cfg.Token, FS: fs})
opt := http.WithClientTokenGenerator("", httptoken.NewGenerator(tkn))
conn, err := http.NewClient(opt, http.WithClientFS(fs),
    http.WithClientTimeout(cfg.Timeout), http.WithClientTLS(cfg.TLS),
    http.WithClientBreaker(breaker.NewConfig(cfg.Breaker)),
)
```

Validate the configured [HTTP destination](transport.md#sharing-an-http-client) before using the client.

For gRPC use `transport/grpc/token.NewGenerator` with
`transport/grpc.WithClientTokenGenerator`. Both transports resolve the source
on each request or RPC, including when a stream opens. A missing or empty
credential fails the call before transmission. The destination registry
supplies the subject. The client's user ID and request audience do not change
the credential.

For opaque tokens, `token.Token.Generate` reads the configured bearer.
With only a server registry it returns `ErrInvalidConfig`. Use
`opaque.Token.Generate` to issue credentials offline.

A configured generator replaces any caller-supplied authorization value.
Omit `WithClientTokenGenerator` to supply the HTTP header or gRPC metadata
yourself.

### Rotation

To rotate a token, add a new ID and digest with the same subject, restart every
instance, and deliver the new bearer token to the caller. Once the caller has
switched, remove the old ID and restart every instance again. Each instance
keeps the registry it loaded at startup. A token stops verifying at its expiry.
Changing the service name invalidates previously issued tokens and requires
issuing replacements for the new name.

## Access control (Casbin)

Access control is configured once at the transport level and shared by all
enabled HTTP and gRPC server stacks:

```yaml
transport:
  access:
    model: file:./config/rbac.conf
    policy: file:./config/rbac.csv
```

When `access` is configured, the standard HTTP and gRPC server stacks enforce
the policy after token authentication and before application handlers run. Omit
`access` to leave transport authorization disabled.

The model is based on Casbin RBAC:
<https://github.com/casbin/casbin/blob/master/examples/rbac_model.conf>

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

Policies use the verified user id as `sub`, `meta.TransportServiceMethod` as
`obj`, and `invoke` as `act`. Example `rbac.csv`:

```csv
p, reader, http:GET /users/{id}, invoke
p, writer, http:POST /users, invoke
p, greeter, grpc:/greet.v1.GreeterService/SayHello, invoke
g, frontend, reader
g, admin, reader
g, admin, writer
g, billing-service, greeter
```

The `p` rows define permissions and must match the model's `p = sub, obj, act`
shape, so they include `invoke`. The `g` rows define role membership and match
`g = _, _`, so they only contain `subject, role`.

> [!WARNING]
> Casbin's string policy adapter can skip malformed policy rows without failing
> startup. Validate policy files before deployment; a successful startup does
> not prove that every configured row was loaded.

HTTP access policies use the matched route pattern when available, such as
`http:GET /users/{id}`. JWT and PASETO audiences use the concrete method and
path, such as `GET /users/123`. For gRPC, the policy object includes the
transport prefix, such as `grpc:/greet.v1.GreeterService/SayHello`. The JWT
or PASETO audience is the full method name, such as
`/greet.v1.GreeterService/SayHello`.

> [!NOTE]
> `access.model` and `access.policy` are resolved through `os.FS.ReadSource`; use `file:` for files, `env:` for environment-provided content, or literal content.
>
> Access config builds an injectable controller for authorization checks. The built-in HTTP and gRPC server stacks authenticate tokens, store the verified user id, and enforce the configured Casbin policy before application handlers run.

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

All token `exp` and non-zero `leeway` values are Go duration strings and must be positive whole-second durations. Values such
as `1s`, `15m`, and `24h` validate; sub-second values such as `500ms` do not.

### Upgrading JWT callers

`token/jwt` now exposes the [golang-jwt v5](https://github.com/golang-jwt/jwt/blob/main/MIGRATION_GUIDE.md)
claims and signing method types. Update direct v4 imports and any custom
implementations of those interfaces. Existing EdDSA tokens and key configuration
keep the same format.

The `jwt.ValidationError` alias has been removed. Use `errors.Is` with
`jwt.ErrTokenMalformed`, `jwt.ErrTokenSignatureInvalid`, or
`jwt.ErrTokenUnverifiable` to classify parser and verification errors.
The `token` facade still reports malformed tokens and bad signatures as
`token/errors.ErrInvalidMatch`.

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
