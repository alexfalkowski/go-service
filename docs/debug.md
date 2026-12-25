# 🛠️ Debug endpoints

[← Back to README](../README.md)

Add `transport.debug` to enable a separate HTTP listener. An empty block also enables it. Omit the block to disable all debug endpoints.

```yaml
transport:
  debug:
    address: tcp://localhost:6060
```

All debug endpoints use the service prefix `/<name>/debug/...`.

> [!WARNING]
> If `transport.debug.address` is omitted while debug is enabled, the debug server binds to `tcp://:6060`. Set an explicit address, TLS/mTLS, and network or policy controls appropriate for the deployment.

## Migrating an existing service

Move the entire top-level `debug` block under `transport`, alongside `http` and `grpc`. The old key no longer enables the listener. Keep your existing address, TLS settings and endpoint paths.

In Go, [update your imports](transport.md#migrating-transport-imports) and use `cfg.Transport.Debug` in place of `cfg.Debug`. Check that `cfg.Transport` is present before accessing it. The standard `module.Server` bundle includes `debug.Module` through `transport.Module`. Remove any separate registration of `debug.Module` when composing these modules.

## TLS

```yaml
transport:
  debug:
    address: tcp://localhost:6060
    tls:
      cert: file:test/certs/cert.pem
      key: file:test/certs/key.pem
      ca: file:test/certs/rootCA.pem
```

Debug TLS requires both `cert` and `key`. Set `ca` to require client certificates.

## statsviz

```http
GET http://localhost:6060/<name>/debug/statsviz
```

<https://github.com/arl/statsviz>

## pprof

```http
GET http://localhost:6060/<name>/debug/pprof/
GET http://localhost:6060/<name>/debug/pprof/cmdline
GET http://localhost:6060/<name>/debug/pprof/profile
GET http://localhost:6060/<name>/debug/pprof/symbol
GET http://localhost:6060/<name>/debug/pprof/trace
```

<https://pkg.go.dev/net/http/pprof>

## fgprof

```http
GET http://localhost:6060/<name>/debug/fgprof?seconds=10
```

<https://pkg.go.dev/github.com/felixge/fgprof>
