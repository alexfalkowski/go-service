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

In the Go Service repository, `make kind=configs/config encode-config` uses GNU `base64 -w 0` to encode the YAML fixture. Add the `yaml:` prefix before using its output.

### Default file lookup

An empty value or a value without a prefix triggers default lookup. To use a specific path, include the `file:` prefix.

The decoder looks for `<serviceName>.yaml`, then `.hjson`, `.toml` and `.json`. For each extension it checks these directories in order.

1. The executable directory.
2. The service directory under `os.UserConfigDir()`, such as `$XDG_CONFIG_HOME/<serviceName>/` on Linux.
3. `/etc/<serviceName>/`.

> [!IMPORTANT]
> Default lookup resolves the user config directory before checking files. Provide `HOME` or `XDG_CONFIG_HOME` as required by the platform. If the runtime cannot supply a user config directory, use an explicit `file:` or `env:` source.

## Standard settings

[config.Config](../config/config.go) defines the top-level fields `cache`, `crypto`, `feature`, `id`, `sql`, `telemetry`, `time`, `transport` and `environment`. Most optional blocks are pointers. Omitting a block usually disables that subsystem.

Set `environment` to supply an `env.Environment` value to your application.

```yaml
environment: development
```

## Source strings

Fields such as TLS keys, webhook secrets, [password hashes](tokens.md#local-mvc-accounts) and [SQL connection strings](sql.md) accept source strings. Use a file or an environment variable for credentials. Each source supplies one value in the format the field expects. Only a complete configuration passed via `-config env:NAME` needs the extra `<extension>:<base64-content>` wrapper.

| Field value | How `os.FS.ReadSource` resolves it |
| --- | --- |
| `env:NAME` | Reads the exact value of `NAME`. An unset variable fails. An explicitly empty variable returns an empty value. |
| `file:/path/to/secret` | Cleans the path and reads the file, trimming leading and trailing whitespace. |
| Any other value | Uses the literal string with whitespace preserved. |

For example, this [webhook configuration](webhooks.md) reads the Base64-encoded signing key from `WEBHOOK_SECRET`.

```yaml
transport:
  hooks:
    key: current
    secrets:
      current: env:WEBHOOK_SECRET
```

## Typed decoding and validation

The standard bundles reject empty configurations, including zero values of types that contain maps or slices. They validate the decoded fields before starting the service.

To add application settings, embed `*config.Config` in your own type. This example uses `github.com/alexfalkowski/go-service/v4/config` and `github.com/alexfalkowski/go-signal/v2`. It requires a worker queue and supplies `*WorkerConfig` to your worker constructor.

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
