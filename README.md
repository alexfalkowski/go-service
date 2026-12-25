![Gopher](assets/gopher.png)
[![CircleCI](https://circleci.com/gh/alexfalkowski/go-service.svg?style=shield)](https://circleci.com/gh/alexfalkowski/go-service)
[![codecov](https://codecov.io/gh/alexfalkowski/go-service/graph/badge.svg?token=AGP01JOTM0)](https://codecov.io/gh/alexfalkowski/go-service)
[![Go Report Card](https://goreportcard.com/badge/github.com/alexfalkowski/go-service/v4)](https://goreportcard.com/report/github.com/alexfalkowski/go-service/v4)
[![Go Reference](https://pkg.go.dev/badge/github.com/alexfalkowski/go-service/v4.svg)](https://pkg.go.dev/github.com/alexfalkowski/go-service/v4)
[![Stability: Active](https://masterminds.github.io/stability/active.svg)](https://masterminds.github.io/stability/active.html)

# 🧰 Go Service

Use Go Service to build HTTP and gRPC services, command-line clients and batch jobs. Your application supplies the handlers, business logic and configuration. The framework manages startup, shutdown and shared dependencies.

---

## 🚀 Install

Start a long-running service with [`go-service-template`](https://github.com/alexfalkowski/go-service-template) and a short-lived command or batch job with [`go-client-template`](https://github.com/alexfalkowski/go-client-template). Both templates include a `main` package and command setup.

To add Go Service to an existing module, run the following command.

```sh
go get github.com/alexfalkowski/go-service/v4
```

Use the Go version declared in `go.mod` or newer when installing or building this module.

### Migrating from v3 to v4

> [!WARNING]
> **Authentication is opt-in in v4.** An HTTP route or gRPC method without an applicable policy is public. Configuring verifiers and Casbin grants alone leaves it public.

1. Install v4 with the command above and change the `/v3` suffix in Go Service imports to `/v4`. Follow the [transport import changes](docs/transport.md#migrating-transport-imports) for token, access, hooks, retry and debug packages.
2. Move `debug` and `hooks` to `transport.debug` and `transport.hooks`. Remove `token.kind` from server and client configuration.
3. Review every [HTTP route](docs/tokens.md#selecting-a-token-kind-per-http-route) and [gRPC service or method](docs/tokens.md#selecting-a-token-kind-per-grpc-method). Select the required credential and grant access to each protected endpoint. [Choose a generator](docs/tokens.md#upgrading-go-token-constructors) for each outbound client that sends tokens.
4. Run `go mod tidy`, refresh vendored dependencies if applicable, and test both public and protected endpoints before deploying.

---

## 🧩 Dependency Injection (go-signal)

Go Service uses [go-signal v2](https://github.com/alexfalkowski/go-signal) for dependency injection and application lifecycle management. Import `github.com/alexfalkowski/go-signal/v2` as `signal`. Use `signal.Constructor` for dependencies your application provides and `signal.Register` for startup tasks such as [registering routes](docs/tokens.md#selecting-a-token-kind-per-http-route).

### Migrating from v2

If you still use v2, apply these dependency injection and lifecycle changes alongside the [v4 migration](#migrating-from-v3-to-v4).

- The `github.com/alexfalkowski/go-service/v2/di` package has been removed. Import `github.com/alexfalkowski/go-signal/v2` and replace `di.Module`, `di.Constructor`, `di.Register`, `di.Decorate`, `di.In`, and `di.Out` with their `signal` equivalents. Replace `di.Option` and direct Fx options with `signal.Option` and go-signal options. The existing `cli.Option` alias remains available.
- Replace direct `di.New` startup with `cli.Application` for each command. Server commands run until shutdown and client commands exit after their startup work completes. The CLI manages startup, rollback and cleanup.
- Request shutdown with `shutdowner.Shutdown(code)`, which returns no value. Remove `di.ExitCode` and `di.ShutdownOption`. `cli.Application.RunCode` preserves non-zero requested codes, including when joined with startup or cleanup errors. Replace `di.RootCause` with `signal.RootCause` when reporting construction errors.
- Remove `di.Recover()` and `di.NoLogger`. Construction and hook panics are recovered automatically, and go-signal does not install an application logger.
- Use `signal.StartTimeout` and `signal.StopTimeout` with standard `time.Duration` values. Both default to 15 seconds and reject non-positive values during construction. Cleanup gets a fresh deadline after cancellation or startup failure. Hooks must honor cancellation; a hook that outlives startup's deadline is cleaned up after it completes.
- Replace `fxtest.NewLifecycle` with `signaltest.NewLifecycle` from `github.com/alexfalkowski/go-signal/v2/signaltest`.

### Module bundles

Choose a bundle for your command and add your own service modules alongside it.

- `module.Server` runs HTTP and gRPC services and provides health checks, telemetry, configuration, cache and database access.
- `module.Client` supports short-lived commands and batch jobs with configuration, telemetry, cache, database access and HTTP codecs.
- Both include `module.Library`, which supplies common dependencies such as ID generators, encoders and compression codecs.

### Minimal CLI bootstrap example

The server template sets up the CLI in `main`. This example starts a service with a default configuration file and lets the operator override it with `-config` or `-c`.

```go
package main

import (
    "github.com/alexfalkowski/go-service/v4/cli"
    "github.com/alexfalkowski/go-service/v4/context"
    "github.com/alexfalkowski/go-service/v4/module"
    "github.com/alexfalkowski/go-service/v4/os"
)

func main() {
    app := cli.NewApplication(func(commander cli.Commander) {
        serve := commander.AddServer("serve", "Run the service", module.Server)
        serve.AddConfig("file:./config.yaml") // adds the `-config` / `-c` config flag with this default
    })

    os.Exit(app.RunCode(context.Background()))
}
```

The `file:./config.yaml` default above expects a non-empty config file. A minimal server config can start with the environment plus one enabled transport:

```yaml
environment: development
transport:
  http:
    address: tcp://localhost:8000
    timeout: 10s
```

Use `app.RunCode(context.Background())` from `main` when exiting the process. It returns `os.ExitCodeSuccess` on success, returns a requested non-zero shutdown exit code such as `os.ExitCodeServeFailure`, and returns `os.ExitCodeFailure` for other errors. Use `app.Run(context.Background())` in tests or embedding code that needs to inspect the returned error.

---

## 🖥️ CLI

Use `commander.AddServer` with `module.Server` for a long-running process. Use `commander.AddClient` with `module.Client` for a migration, administrative command or batch job. Register the command's work in an `OnStart` hook and return any error to the CLI.

---

## 🗂️ Repository layout

- `cli/` and `module/` provide application commands and module bundles.
- `config/` defines the standard configuration and validates the settings your service loads.
- `net/http/rest`, `net/http/rpc` and `net/http/mvc` provide the servers you use to register routes and views.
- `transport/` provides HTTP and gRPC clients and server configuration, including authentication, retries and limits.
- `cache/`, `database/sql/`, `feature/` and `telemetry/` provide dependencies your application can request through DI.

---

## ⚙️ Configuration

### Supported config formats

The config decoder supports:

- JSON
- HJSON (`github.com/hjson/hjson-go/v4`)
- TOML (`github.com/BurntSushi/toml`)
- YAML (`go.yaml.in/yaml/v3`)

### Selecting the config source (`-config` / `-c` flags)

Config input is routed by flags called `-config` and `-c`:

- `file:<path>` Read config from a file at `<path>`; parser is selected from the file extension (`.json`, `.hjson`, `.yaml`, `.toml`).

- `env:<ENV_VAR>` Read config from env var `<ENV_VAR>`. The env var value must be formatted as:

  `"<extension>:<base64-content>"`

  Example format: `yaml:ZW52aXJvbm1lbnQ6IGRldmVsb3BtZW50Cg==`

  Example commands:

  ```sh
  # Linux (GNU base64)
  export SERVICE_CONFIG="yaml:$(base64 -w 0 < ./config.yaml)"
  ./your-service serve -config env:SERVICE_CONFIG
  ```

  ```sh
  # macOS/BSD base64
  export SERVICE_CONFIG="yaml:$(base64 < ./config.yaml | tr -d '\n')"
  ./your-service serve -c env:SERVICE_CONFIG
  ```

  HJSON works the same way, for example `hjson:<base64-content>`.

  The repository helper `make kind=configs/config encode-config` uses GNU `base64 -w 0`; on macOS/BSD, use `base64 | tr -d '\n'` for the equivalent single-line payload.

- Unsupported explicit `kind:location` prefixes fail startup instead of falling back to another source.

- Unprefixed values, including an empty value, fall back to **default lookup**, searching for:

  `<serviceName>.{yaml,hjson,toml,json}`

  Default lookup checks extensions first (`.yaml`, `.hjson`, `.toml`, `.json`), and for each extension checks:
  - executable directory
  - `$XDG_CONFIG_HOME/<serviceName>/` (via `os.UserConfigDir()`)
  - `/etc/<serviceName>/`

> [!IMPORTANT]
> Because the user config directory is part of that search, runtimes using default lookup are expected to provide `HOME` or `XDG_CONFIG_HOME`. Services that cannot rely on those environment variables should pass an explicit `-config file:<path>` or `-config env:<ENV_VAR>` source.

### Typed decoding and validation

The standard bundles decode and validate your configuration at startup. They reject empty configurations, including zero values of types that contain maps or slices.

To add your own settings, embed `*config.Config` in a service configuration type. For example, this module requires a worker queue and makes `*WorkerConfig` available to your worker constructor.

```go
type WorkerConfig struct {
    Queue string `yaml:"queue" json:"queue" toml:"queue" validate:"required"`
}

type AppConfig struct {
    Worker         *WorkerConfig `yaml:"worker" json:"worker" toml:"worker" validate:"required"`
    *config.Config `yaml:",inline" json:",inline" toml:",inline" validate:"required"`
}

func sharedConfig(cfg *AppConfig) *config.Config {
    return cfg.Config
}

func workerConfig(cfg *AppConfig) *WorkerConfig {
    return cfg.Worker
}

var AppConfigModule = signal.Module(
    signal.Constructor(config.NewConfig[AppConfig]),
    signal.Decorate(sharedConfig),
    signal.Constructor(workerConfig),
)
```

Add `AppConfigModule` alongside `module.Server` or `module.Client`. Your worker can request `*WorkerConfig` while the framework uses the embedded configuration for transports, SQL and telemetry. The service reads the configuration once.

### The standard top-level config shape

The canonical top-level config type is `config.Config` (in `config/config.go`). It contains:

- `cache`, `crypto`, `feature`, `id`, `sql`, `telemetry`, `time`, `transport`, `environment`

Most sub-configs are optional pointers. Conventionally, `nil` means **disabled**.

---

## 🔐 Source strings (secrets, DSNs, paths)

Many fields accept a _source string_ rather than only a literal:

- `env:NAME` → read from environment variable `NAME` (fails if `NAME` is unset; resolves to an empty value if `NAME` is explicitly set to `""`)
- `file:/path/to/thing` → read from filesystem after path cleaning; returned bytes are trimmed of leading and trailing whitespace
- otherwise → treat as literal string

This is used for secrets and key material (TLS keys, HMAC keys, webhook secrets, SQL DSNs, etc). `env:` values and literal values are returned exactly as provided; they are not trimmed.

Example:

```yaml
transport:
  hooks:
    key: current
    secrets:
      current: env:WEBHOOK_SECRET
```

---

## 🌍 Environment

Top-level environment is:

```yaml
environment: development
```

This is an `env.Environment` value used to drive environment-specific behavior in services.

---

## 🗜️ Compression

Compression kinds used by subsystems that support compression:

- `none`
- `zstd`
- `snappy`

For files or other byte streams, request a `*stream.Map` from `compress/stream` in your constructor. Call `Get(kind)` on the injected registry to select a codec. It returns `nil` for an unavailable kind. For byte slices, request a `*compress.Map`.

Call `Compress(ctx, dst, src)` or `Decompress(ctx, dst, src)` on the streaming codec to copy with bounded memory. Both calls leave `src` and `dst` open. Cancellation is checked during copying, and interrupting blocked I/O depends on the reader or writer. An error can leave partial output in `dst`.

Both APIs use standard Zstandard frames. The streaming decoder reads self-contained `.zst` frames with windows up to 256 MB (256,000,000 bytes). See the [Zstandard frame specification](https://www.rfc-editor.org/rfc/rfc8878.html).

Snappy uses its framing format for streams and its block format for byte slices. The `none` codec copies bytes unchanged.

If you used `s2`, switch to `snappy` or `zstd`. Use an S2-compatible reader to convert any stored S2 blocks or streams you need to keep. Changing the cache compressor starts a fresh key namespace. See [cache configuration](docs/cache.md).

---

## 🧾 Encoders

Encoding kinds used by subsystems that support encoding. `encoding.Map` registers each encoder under exactly one canonical kind (no aliases):

- `json`
- `hjson`
- `toml`
- `yaml`
- `msgpack`
- `protobuf`
- `protojson`
- `prototext`
- `gob`
- `bytes`

> [!NOTE]
>
> - `bytes` is the passthrough encoder for `io.ReaderFrom`/`io.WriterTo` payloads.
> - HTTP media-type aliases such as `pb`, `proto`, `protobin`, `pbbin`, `pbtxt`, `prototxt`, `pbjson`, `octet-stream`, `plain`, and `yml` are resolved to the canonical kinds above by `net/http/content/unary` before they ever reach this registry. See [HTTP content types](docs/transport.md#http-content-types).
> - `encoding/stream.Map` is a separate registry for streaming (multi-value) encoding — `json`, `msgpack`, `gob`, `yaml` — used by [HTTP streaming (NDJSON)](docs/transport.md#http-streaming-ndjson), not by this single-value registry.
> - Not every kind in this registry is interchangeable for HTTP request-body decoding: `msgpack` and `gob` remain valid response codecs but are rejected as a request `Content-Type`. See [HTTP content types](docs/transport.md#http-content-types).

---

## 💾 Cache

Set `cache.kind` to `redis` or `ttlcache`. Use `cache.Get` and `cache.Persist` with the request context. Omit the cache block to disable caching.

See [docs/cache.md](docs/cache.md) for the config shape, driver semantics, size/entry limits, key-namespace implications of `compressor`/`encoder`, and `Cache.Flush` behavior.

---

## 🚩 Feature flags (OpenFeature)

Supply an `openfeature.FeatureProvider` in your application module and configure it under `feature`. Request `*openfeature.Client` in the components that evaluate flags. The framework registers the provider at startup and shuts it down with the application.

See [docs/feature-flags.md](docs/feature-flags.md) for provider configuration and registration.

---

## 🪝 Webhooks (Standard Webhooks)

Configure `transport.hooks` to sign and verify Standard Webhooks with key rotation and an optional clock-skew `leeway`.

See [docs/webhooks.md](docs/webhooks.md) for the config shape, signing/verification behavior, `leeway`, idempotency guidance, and the CloudEvents structured-encoding requirement.

---

## 🆔 ID generation

Request `id.Generator` in your constructor and call `Generate()` to create an ID. Choose the format with `id.kind`.

- `uuid`
- `ksuid`
- `nanoid`
- `ulid`
- `xid`

Config:

```yaml
id:
  kind: uuid
```

> [!NOTE]
> ID generators produce operational identifiers such as request ids, webhook ids, and token `jti` values. They are not a secret-material API and should not be used as passwords, bearer tokens, or other credentials. Omit `id` entirely to select the `uuid` default. If `id` is present, `kind` must be one of the supported registered kinds. Sortable kinds such as `ksuid`, `ulid`, and `xid` expose ordering characteristics.

---

## 🚀 Runtime enhancements

Server commands created through `cli.Application.AddServer` include `runtime.Module`, which currently enables:

- [automemlimit](https://github.com/KimMachineGun/automemlimit)

> [!NOTE]
> This registration is best-effort and does not fail startup if a memory limit cannot be applied. When automemlimit detects an unlimited cgroup and `GOMEMLIMIT` is not already configured, it sets Go's runtime memory limit to `math.MaxInt64`, replacing any programmatic limit applied before startup. For a client command, include `runtime.Module` if you want this behavior.

---

## 🐘 SQL (Postgres)

Configure PostgreSQL under `sql.pg` for both services and client commands. Your constructors can request `*sql.DBs` from go-service’s `database/sql` package. Omit `sql.pg` to disable PostgreSQL.

See [docs/sql.md](docs/sql.md) for the config shape, reader/writer pool settings, DSN resolution, ping/health-check guidance, and dependencies.

---

## 🩺 Health

Health checks are based on [go-health](https://github.com/alexfalkowski/go-health) and expose Kubernetes-style `/<name>/healthz`, `/<name>/livez`, and `/<name>/readyz` endpoints, plus the standard gRPC `grpc.health.v1.Health` service when gRPC transport is enabled.

`module.Server` installs the HTTP/gRPC health transports, but services own the checks and observer mapping.

See [docs/health.md](docs/health.md) for endpoint behavior, checker wiring, and the gRPC health protocol.

---

## 📡 Telemetry

Telemetry config root is `telemetry.Config`, covering resource attributes, metadata size limits, propagation formats, and the logger/metrics/tracer signals.

HTTP and gRPC automatically collect one operation summary when a logger is present. See [Adopting operation logs](docs/telemetry.md#adopting-operation-logs) for client wiring, application fields, background jobs and sampling checks.

See [docs/telemetry.md](docs/telemetry.md) for the config shape, metadata, propagation, logging (JSON/text/tint/OTLP), metrics (Prometheus/OTLP, histogram buckets), tracing, libraries used, and dependencies.

---

## 🎫 Tokens

> [!WARNING]
> **Breaking change. Authentication is opt-in.** Before upgrading, audit every HTTP route and gRPC service. Endpoints without an applicable policy are public and skip both token verification and Casbin, even when verifiers and grants are configured.

Remove `token.kind`. Configure the verifiers you need under `transport.http.token` and `transport.grpc.token`. Use `auth.JWT`, `auth.Paseto` or `auth.Opaque` from `transport/auth` to protect each [HTTP route](docs/tokens.md#selecting-a-token-kind-per-http-route) or [gRPC service or method](docs/tokens.md#selecting-a-token-kind-per-grpc-method). Every protected endpoint requires a matching `transport.access` grant. Use `auth.None` to make a method public on a protected service.

See [docs/tokens.md](docs/tokens.md) for configuration examples, offline opaque token issuance, key rotation, and access control.

---

## 🚦 Limiter

Limiter config is `transport/limiter.Config`, typically applied at transport level. Built-in key kinds are `user-id`, `transport-service-method`, `service-method`, `ip`, and `user-agent`.

Use [`limiter.paths`](docs/limiter.md#per-path-quotas) to set independent quotas for HTTP routes and gRPC methods. See [docs/limiter.md](docs/limiter.md) for defaults, key semantics, and response headers/metadata.

---

## 🕒 Time (network time)

Time config:

```yaml
time:
  kind: nts
  endpoint: time.cloudflare.com
  timeout: 2s
```

Supported kinds:

- `ntp`
- `nts`

Omit the `time` block to disable network time. If the block is present, `kind` must be `ntp` or `nts`; empty or unknown kinds fail startup with the time provider not found error. `endpoint` identifies the server or pool used when the network time provider performs I/O. `timeout` bounds network operations for the selected provider; a zero value uses the upstream client's default timeout, and negative values are invalid.

---

## 🌍 Localization (i18n)

`i18n` provides application-owned translation catalogs with named variables, plural forms, and fallback messages. Catalogs are independent of HTTP and can be shared by MVC views, workers, and CLI commands.

See [docs/i18n.md](docs/i18n.md) for message files, catalog registration, language selection and MVC integration.

---

## 🌐 Transport

Enable HTTP or gRPC under `transport` in your service configuration. Use the injected REST, RPC and MVC servers to register HTTP routes. You can also receive signed CloudEvents.

See [docs/transport.md](docs/transport.md) for server configuration and TLS, HTTP content types and streaming (NDJSON), route policy, route-miss and MVC error handling, forwarded-IP/reflection posture, and client-side circuit breakers and retries.

---

## 🔑 Cryptography

The crypto root config is `crypto.Config` and supports AES, Ed25519, HMAC, and RSA key types. Most fields are source strings.

See [docs/crypto.md](docs/crypto.md) for the config shape, key format requirements, the `crypto.Message` encryption API, and dependencies.

---

## 🛠️ Debug endpoints

Set `transport.debug` to expose `statsviz`, `pprof`, and `fgprof` under `/<name>/debug/...`, optionally behind TLS.

See [docs/debug.md](docs/debug.md) for the config shape, endpoint paths, and TLS setup.

---

## 🧑‍💻 Development

This repo generally follows the [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md) and uses a `bin/` git submodule for `make` targets; run `make help` to discover them.

See [docs/development.md](docs/development.md) for repo setup, development dependencies, tests, lint/format, security checks, benchmarks, fuzz tests, coverage reports, code generation, and architecture diagrams.
