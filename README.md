![Gopher](assets/gopher.png)
[![CircleCI](https://circleci.com/gh/alexfalkowski/go-service.svg?style=shield)](https://circleci.com/gh/alexfalkowski/go-service)
[![codecov](https://codecov.io/gh/alexfalkowski/go-service/graph/badge.svg?token=AGP01JOTM0)](https://codecov.io/gh/alexfalkowski/go-service)
[![Go Report Card](https://goreportcard.com/badge/github.com/alexfalkowski/go-service/v4)](https://goreportcard.com/report/github.com/alexfalkowski/go-service/v4)
[![Go Reference](https://pkg.go.dev/badge/github.com/alexfalkowski/go-service/v4.svg)](https://pkg.go.dev/github.com/alexfalkowski/go-service/v4)
[![Stability: Active](https://masterminds.github.io/stability/active.svg)](https://masterminds.github.io/stability/active.html)

# 🧰 Go Service

Use Go Service to build HTTP and gRPC services, command-line clients and batch jobs. Your application supplies the handlers, business logic and configuration. The framework manages startup, shutdown and shared dependencies.

## 🚀 Install

Use the Go version declared in [go.mod](go.mod) or newer. For a ready-made project, start with the [service template](https://github.com/alexfalkowski/go-service-template) or the [client and batch job template](https://github.com/alexfalkowski/go-client-template).

To try the example below, start in an empty directory. Skip `go mod init` if you already have a Go module.

```sh
go mod init example.com/hello
go get github.com/alexfalkowski/go-service/v4
```

## 👋 Run an HTTP service

Save this as `main.go`. The `serve` command starts an HTTP server with one application route at `/hello`. `module.Server` also registers [health endpoints](docs/health.md). They return HTTP 503 in this example because it registers no health observers.

> [!WARNING]
> The `/hello` route is public. See [Tokens and access control](docs/tokens.md) to protect your endpoints.

```go
package main

import (
	"github.com/alexfalkowski/go-service/v4/cli"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/module"
	"github.com/alexfalkowski/go-service/v4/net/http/rest"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-signal/v2"
)

type greeting struct {
	Message string `json:"message"`
}

func registerRoutes(server *rest.Server) {
	server.Get("/hello", func(context.Context) (*greeting, error) {
		return &greeting{Message: "Hello!"}, nil
	})
}

func main() {
	app := cli.NewApplication(func(commander cli.Commander) {
		serve := commander.AddServer("serve", "Run the service", module.Server, signal.Register(registerRoutes))
		serve.AddConfig("file:./config.yaml")
	})

	os.Exit(app.RunCode(context.Background()))
}
```

Save `config.yaml` next to `main.go` to listen on the local machine.

```yaml
environment: development
transport:
  http:
    address: tcp://127.0.0.1:8000
    timeout: 10s
```

Start the service from that directory.

```sh
go mod tidy
go run . serve
```

In another terminal, request the greeting.

```sh
curl http://127.0.0.1:8000/hello
```

The service returns HTTP 200 with this JSON body.

```json
{
  "message": "Hello!"
}
```

Press Ctrl+C in the first terminal to stop the service.

## 🧩 Module bundles

Choose `module.Server` with `AddServer` for a long-running HTTP or gRPC service. Choose `module.Client` with `AddClient` for a batch job or administrative command.

In the example above, `signal.Register(registerRoutes)` asks go-signal to run your function at startup. The server bundle supplies the `*rest.Server` argument. To use configuration, logging, a cache or a database in your own components, [request the dependencies you need](docs/cli.md#supply-application-dependencies) in their constructors.

## 📚 Guides

| Topic | Guides |
| --- | --- |
| Application setup | [CLI and dependency injection](docs/cli.md) · [Configuration](docs/configuration.md) · [Secret sources](docs/configuration.md#source-strings) |
| HTTP and gRPC | [Transport](docs/transport.md) · [Rate limits](docs/limiter.md) · [Webhooks](docs/webhooks.md) |
| Security | [Tokens and access control](docs/tokens.md) · [Local MVC accounts](docs/tokens.md#local-mvc-accounts) · [Cryptography](docs/crypto.md) |
| Data | [PostgreSQL](docs/sql.md) · [Cache](docs/cache.md) · [Encoding and compression](docs/encoding.md) |
| Application features | [Feature flags](docs/feature-flags.md) · [Localization](docs/i18n.md) · [Runtime, IDs and network time](docs/runtime.md) |
| Operations | [Health checks](docs/health.md) · [Telemetry](docs/telemetry.md) · [Debug endpoints](docs/debug.md) |

## 🧑‍💻 Development

See the [development guide](docs/development.md) for the repository layout, local setup, tests and lint checks.
