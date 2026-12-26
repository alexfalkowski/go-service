# 🖥️ CLI and dependency injection

[← Back to README](../README.md)

Create a CLI with `cli.NewApplication` and register each command under a unique name. The [HTTP example](../README.md#-run-an-http-service) shows a complete `main.go` and configuration file.

## Choose a command

| Command | Bundle | Lifecycle |
| --- | --- | --- |
| `commander.AddServer` | `module.Server` | Starts the service and waits for a shutdown request, SIGINT, SIGTERM or context cancellation. |
| `commander.AddClient` | `module.Client` | Runs startup hooks and then stops the application. Use it for a batch job or administrative command. |

For a client command, run the job in a lifecycle `OnStart` hook and return any error to the CLI. Constructors and registration functions run while the application is being assembled. Use them to wire dependencies and register hooks.

Startup and shutdown each have a default deadline of 15 seconds. The startup deadline covers the entire client job. For a longer job, pass an option such as `signal.StartTimeout(5 * time.Minute)` to `AddClient`. Use `signal.StopTimeout` to adjust the cleanup deadline. Both options take a positive `time.Duration` from the Go standard library.

Have hooks honor context cancellation. The CLI can return a timeout while a hook that ignores cancellation is still running.

## Supply application dependencies

Go Service uses [go-signal v2](https://github.com/alexfalkowski/go-signal) for dependency injection and lifecycle management. Import `github.com/alexfalkowski/go-signal/v2` as `signal`.

- Use `signal.Constructor` to provide a dependency such as a repository or an API client.
- Use `signal.Register` for setup such as [registering HTTP routes](tokens.md#selecting-a-token-kind-per-http-route). Go-signal supplies the arguments to your registration function.
- Group related options with `signal.Module` and pass the module alongside `module.Server` or `module.Client`. See [application-specific configuration](configuration.md#typed-decoding-and-validation) for an example.

## Select a configuration file

Call `AddConfig` on the command before running the application. In the README example, `serve.AddConfig("file:./config.yaml")` sets a default relative to the working directory. To override it, pass `-config` or `-c` after the command name.

```sh
go run . serve -config file:./config.yaml
```

See [configuration sources](configuration.md#select-a-configuration-source) for environment variables and default file lookup.

## Handle exit codes

In `main`, pass `app.RunCode(context.Background())` to `os.Exit`. The CLI logs errors and returns `os.ExitCodeSuccess` on success, a requested nonzero shutdown code such as `os.ExitCodeServeFailure` when present, or `os.ExitCodeFailure` for other errors.

Use `app.Run(ctx)` in tests or embedded applications that need to inspect the error.
