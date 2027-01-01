# 🛠️ Debug endpoints

[← Back to README](../README.md)

Add `transport.debug` to enable a separate HTTP listener. An empty block also enables it. Omit the block to disable all debug endpoints.

```yaml
transport:
  debug:
    address: tcp://localhost:6060
```

Replace `<name>` in the examples below with your service name. Use `https` and supply a client certificate if you enable mutual TLS.

> [!WARNING]
> If `transport.debug.address` is omitted while debug is enabled, the debug server binds to `tcp://:6060`. Set an explicit address, TLS/mTLS, and network or policy controls appropriate for the deployment.

## Migrating an existing service

Move the entire top-level `debug` block under `transport`, alongside `http` and `grpc`. The old key no longer enables the listener. Keep your existing address, TLS settings and endpoint paths.

If you previously registered a separate debug module, remove that registration. With `module.Server`, the configuration above is enough. Restart the service and check `/<name>/debug/pprof/` on the debug listener.

## TLS

```yaml
transport:
  debug:
    address: tcp://localhost:6060
    tls:
      cert: file:/run/secrets/cert.pem
      key: file:/run/secrets/key.pem
      ca: file:/run/secrets/rootCA.pem
```

Debug TLS requires both `cert` and `key`. Set `ca` to require client certificates.

## statsviz

Open [statsviz](https://github.com/arl/statsviz) in a browser to watch memory use, garbage collection and goroutines.

```http
GET http://localhost:6060/<name>/debug/statsviz
```

## pprof

Start with the [pprof](https://pkg.go.dev/net/http/pprof) index to choose a profile. Use `profile` for a CPU sample or `trace` for an execution trace.

```http
GET http://localhost:6060/<name>/debug/pprof/
GET http://localhost:6060/<name>/debug/pprof/cmdline
GET http://localhost:6060/<name>/debug/pprof/profile
GET http://localhost:6060/<name>/debug/pprof/symbol
GET http://localhost:6060/<name>/debug/pprof/trace
```

## fgprof

Use [fgprof](https://pkg.go.dev/github.com/felixge/fgprof) to include time spent waiting for I/O in a profile. This request collects ten seconds of activity.

```http
GET http://localhost:6060/<name>/debug/fgprof?seconds=10
```
