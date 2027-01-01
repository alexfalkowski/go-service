# 🚀 Runtime, IDs and network time

[← Back to README](../README.md)

## Memory limits

Server commands automatically use [automemlimit](https://github.com/KimMachineGun/automemlimit) to set the Go memory limit from the container's cgroup. To opt in for a batch job, add `runtime.Module` alongside `module.Client` when registering the command.

Set `GOMEMLIMIT` if you need a specific limit. With no cgroup limit and no `GOMEMLIMIT`, startup can clear a limit set earlier in your code. If automatic configuration fails, the command still starts.

## ID generation

Request `id.Generator` in your constructor and call `Generate()` to create a request ID, webhook ID or token `jti`. Omit the `id` block to use the default `uuid` generator.

```yaml
id:
  kind: uuid
```

When you supply an `id` block, set `kind` to `uuid`, `ksuid`, `nanoid`, `ulid` or `xid`. Sortable IDs such as `ksuid`, `ulid` and `xid` can reveal their creation order.

> [!WARNING]
> Never use generated IDs as passwords, bearer tokens or other credentials. See [tokens](tokens.md) for credential provisioning.

## Network time

Use Network Time Protocol (`ntp`) or Network Time Security (`nts`) to read the time from a remote server. Choose an endpoint reachable from your deployment and set a timeout for network operations.

```yaml
time:
  kind: nts
  endpoint: time.cloudflare.com
  timeout: 2s
```

Request `time.Network` from `github.com/alexfalkowski/go-service/v4/time` in your constructor and handle network errors from `Now()`. If you omit the `time` block, the injected provider is nil. Decide whether your component can run without network time.

If startup fails when you enable network time, check the spelling of `kind` and the timeout. Services that request the provider need a supported kind. Negative timeouts are invalid and zero selects the client's default.
