# 🎫 Tokens

[← Back to README](../README.md)

Token configuration is rooted at `token.Config`, usually nested under transport config as `transport.http.token` and/or `transport.grpc.token` (via the shared server-side transport config).

Supported token `kind` values:

- `jwt`
- `paseto`

## Opaque integration tokens

Use `token/opaque` to provision a reusable credential for an integration.
An offline Go tool can issue a token for the service `example` and the public
token ID `reports`.

```go
generator := rand.NewGenerator(rand.NewReader()) // go-service/v3/crypto/rand
bearer, digest, err := opaque.Generate("example", "reports", generator)
```

Give the caller `bearer`, which has the form `example_reports_<secret>`, through
a secure channel. Store `digest` in `hash`. Keep the bearer value out of
configuration, Git, logs, and telemetry. Use TLS wherever a bearer credential
is sent. The target name must match the server's `SERVICE_NAME`, or its
executable name when `SERVICE_NAME` is unset. Use characters allowed inside an
[RFC 6750 bearer token](https://datatracker.ietf.org/doc/html/rfc6750#section-2.1)
for the service name and ID. Choose an underscore-free ID so the verifier can
locate the secret.

Add the records directly to `transport.opaque.tokens`. Each record
contains a public ID, a subject, the hex-encoded SHA-256 digest of the complete
token, and an optional expiry. The normal configuration decoder reads these
records from YAML, JSON, HJSON, or TOML.

Store `expires_at` in UTC as an RFC 3339 timestamp ending in `Z` so every
instance uses the same deadline. The decoder may accept a timestamp without
a time zone and interpret it using the host's local time.

```yaml
transport:
  opaque:
    tokens:
      - id: reports
        subject: service:reporting
        hash: "<digest returned by opaque.Generate>"
        expires_at: "2027-12-31T23:59:59Z"
```

Restrict who can change these records. The configured subject is the verified
identity and can serve as the Casbin `sub`. Startup rejects missing or duplicate
IDs, IDs containing underscores, blank subjects, invalid digests, and expiries
the decoder cannot parse. Omit `opaque` to disable verification or use
`tokens: []` to accept no tokens.

The standard server bundle calls `cfg.Tokens.Validate()` at startup and makes
`*opaque.Verifier` available for injection. If you construct a verifier directly,
call `cfg.Tokens.Validate()` and check the error before `opaque.NewVerifier(cfg, name)`.
Its `Verify` method checks service scope and expiry and returns the registry
subject. It accepts an audience argument for the shared `token.Verifier`
interface and ignores that argument. Application code must explicitly use the
verifier to authenticate callers. HTTP and gRPC continue using their configured
signed token kinds.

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

For HTTP servers the object uses the matched route pattern when available, such
as `http:GET /users/{id}`. HTTP tokens are authenticated against the concrete
request method and path, such as `GET /users/123`; access policy enforcement
uses the canonical route pattern. gRPC tokens are authenticated against the full
method name, such as `/greet.v1.GreeterService/SayHello`; access policy
enforcement uses the transport service-method object, such as
`grpc:/greet.v1.GreeterService/SayHello`.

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
