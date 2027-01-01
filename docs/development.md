# 🧑‍💻 Development

[← Back to README](../README.md)

## Repository layout

- `cli/` and `module/` provide application commands and module bundles.
- `config/` defines the standard configuration and validates the settings your service loads.
- `net/http/rest`, `net/http/rpc` and `net/http/mvc` provide the servers you use to register routes and views.
- `transport/` provides HTTP and gRPC clients and server configuration, including authentication, retries and limits.
- `cache/`, `database/sql/`, `feature/` and `telemetry/` provide dependencies your application can request through DI.

## Style

This repo generally follows the [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md).

Write a GoDoc comment for every exported identifier. Start the comment with the identifier name or `Deprecated:`.

In user guides, show what a service author configures or registers with `module.Server` or `module.Client` and how to verify the result. See the [documentation guidelines](../AGENTS.md#writing-user-guides).

## Development Dependencies

Install the tools for the targets you plan to run and put them on `PATH`.

- `make`
- `gotestsum` for `make specs`
- `betteralign` and `golangci-lint` for `make lint`
- `govulncheck` and `trivy` for `make sec`
- `mkcert` for local TLS fixtures and `make create-certs`
- `buf` for `make generate`
- `goda` and Graphviz `dot` for `make diagrams`

## Setup (repo)

Initialize the shared `bin/` submodule before running Make targets. Install the local certificate authority and create the TLS fixtures for integration tests.

```sh
git submodule sync
git submodule update --init

mkcert -install
make create-certs

make dep
```

If submodule fetch fails, ensure GitHub SSH access is configured (`.gitmodules` uses `git@github.com:...` URLs).

## Discover targets

```sh
make help
```

## Dependencies (`vendor/` workflow)

After changing Go dependencies, run `make dep` to refresh `vendor/` before running `make specs`. The tests use vendored packages.

## Local integration dependencies

`make start` uses the shared Docker-based environment from the sibling `../docker` repo. It requires Docker and may require GitHub SSH access if that sibling repo must be fetched.

Run `make start` before integration tests and `make stop` when you finish.

## Tests

Run the tests with race detection and coverage enabled.

```sh
make specs
```

Find the JUnit report in `test/reports/specs.xml` and the coverage profile in `test/reports/profile.cov`.

## Lint and format

```sh
make lint
make fix-lint
make format
```

## Security checks

```sh
make sec
```

## Benchmarks

```sh
make benchmarks
make http-benchmarks
make grpc-benchmarks
make limiter-benchmarks
make sql-benchmarks
make cache-benchmarks
make bytes-benchmarks
make strings-benchmarks
make id-benchmarks
make net-http-benchmarks
make http-content-benchmarks
```

## Fuzz tests

```sh
make fuzzes
make bytes-fuzz
make time-fuzz
make encoding-fuzz
make compress-fuzz
make net-fuzz
make package=encoding/json name=FuzzUnmarshal fuzztime=10s fuzz
```

## Coverage reports

```sh
make coverage
make html-coverage
make func-coverage
```

## Code generation (Buf)

After changing protobuf fixtures in `internal/test`, regenerate them. To reproduce the CI check for stale output, run `make generate-stale` from a clean worktree or after staging your fixture and generated-file changes.

```sh
make generate
make generate-stale
```

## Architecture diagrams

Explore the package dependencies for [cryptography](../assets/crypto.png), [database access](../assets/database.png), [telemetry](../assets/telemetry.png) and [transport](../assets/transport.png). Run `make diagrams` to refresh all four diagrams or choose an individual target.

```sh
make diagrams
make crypto-diagram
make database-diagram
make telemetry-diagram
make transport-diagram
```
