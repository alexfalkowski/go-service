# ⚙️ Configuration

[← Back to README](../README.md)

The standard server and client bundles load and validate configuration at startup. The [HTTP example](../README.md#-run-an-http-service) reads `config.yaml` from the working directory. Use [source strings](#source-strings) to keep credentials out of the file.

## Select a configuration source

Register `-config` and its alias `-c` with [AddConfig](cli.md#select-a-configuration-file). Both flags override the command's default. An unsupported `kind:location` prefix fails startup.

### File

Use `file:<path>` to select a specific file. The extension determines the decoder. Supported formats are YAML (`.yaml`), HJSON (`.hjson`), TOML (`.toml`) and JSON (`.json`).

```sh
go run . serve -config file:./config.yaml
```

### Environment variable

Use `env:<NAME>` for a complete configuration stored in an environment variable. Set its value to `<extension>:<base64-content>`, for example `yaml:ZW52aXJvbm1lbnQ6IGRldmVsb3BtZW50Cg==` or `hjson:<base64-content>`.

On Linux with GNU base64, run the following commands from the example directory.

```sh
export SERVICE_CONFIG="yaml:$(base64 -w 0 < ./config.yaml)"
go run . serve -config env:SERVICE_CONFIG
```

On macOS or BSD, remove line breaks from the encoded value.

```sh
export SERVICE_CONFIG="yaml:$(base64 < ./config.yaml | tr -d '\n')"
go run . serve -c env:SERVICE_CONFIG
```

### Default file lookup

An empty value or a value without a prefix triggers default lookup. To use a specific path, include the `file:` prefix.

The decoder looks for `<serviceName>.yaml`, then `.hjson`, `.toml` and `.json`. For each extension it checks these directories in order.

1. The executable directory.
2. The service directory under the user's configuration directory, such as `$XDG_CONFIG_HOME/<serviceName>/` on Linux.
3. `/etc/<serviceName>/`.

> [!IMPORTANT]
> Default lookup resolves the user config directory before checking files. Provide `HOME` or `XDG_CONFIG_HOME` as required by the platform. If the runtime cannot supply a user config directory, use an explicit `file:` or `env:` source.

## Standard settings

Start with the settings your command needs. For example, add [`transport.http`](transport.md#transport-configuration-servers) to serve HTTP requests, [`sql`](sql.md) to connect to PostgreSQL or [`cache`](cache.md) to cache results. Omit optional blocks you don't use. An empty block can enable a feature with default settings, as it does for the [debug listener](debug.md).

Set `environment` to identify the deployment. To use this value in your service, request `env.Environment` in a constructor.

```yaml
environment: development
```

## Source strings

Fields such as TLS keys, webhook secrets and [SQL connection strings](sql.md) accept source strings. Use a file or an environment variable for credentials. Each source supplies one value in the format the field expects. Only a complete configuration passed via `-config env:NAME` needs the extra `<extension>:<base64-content>` wrapper.

| Field value | Value available to the service |
| --- | --- |
| `env:NAME` | The exact value of `NAME`, including whitespace. An unset variable fails. A variable set to an empty string supplies an empty value. |
| `file:/path/to/secret` | File contents with leading and trailing whitespace removed. |
| Any other value | The literal string with whitespace preserved. |

Use only `file:` or `env:` for [local MVC accounts](tokens.md#local-mvc-accounts) and [opaque token registries](tokens.md#opaque-integration-tokens). Supply the complete htpasswd account list or CSV registry in that source. The same whitespace rules apply.

For example, this [webhook configuration](webhooks.md) reads the Base64-encoded signing key from `WEBHOOK_SECRET`.

```yaml
transport:
  hooks:
    key: current
    secrets:
      current: env:WEBHOOK_SECRET
```

## Typed decoding and validation

Add service-specific settings alongside the standard ones in the same file. For example, a worker might require a queue name.

```yaml
environment: development
worker:
  queue: invoices
```

Embed `*config.Config` in your application configuration and mark both `worker` and `queue` as required. Startup fails if either is missing or the queue name is empty. This example uses `github.com/alexfalkowski/go-service/v4/config` and `github.com/alexfalkowski/go-signal/v2`.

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

Add `AppConfigModule` alongside `module.Server` or `module.Client`. Request `*WorkerConfig` in your worker constructor to get the `invoices` queue. The rest of the service continues to use the standard settings from the same file.
