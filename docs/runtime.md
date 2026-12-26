# 🚀 Runtime, IDs and network time

[← Back to README](../README.md)

## Memory limits

Server commands created with `cli.Application.AddServer` include `runtime.Module`. It uses [automemlimit](https://github.com/KimMachineGun/automemlimit) to set the Go memory limit. If it cannot apply a limit, startup continues. To enable the same behavior for a client command, include `runtime.Module` when registering it.

> [!NOTE]
> If the cgroup has no memory limit and `GOMEMLIMIT` is unset, automemlimit sets the Go memory limit to `math.MaxInt64`. This replaces any programmatic limit set before startup.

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

Request `time.Network` from `github.com/alexfalkowski/go-service/v4/time` in your constructor. If you omit the `time` block, the provider is nil. Otherwise, call `Now()` on the provider and handle any network error.

Choose Network Time Protocol (`ntp`) or Network Time Security (`nts`).

```yaml
time:
  kind: nts
  endpoint: time.cloudflare.com
  timeout: 2s
```

- The framework checks `kind` only when a component requests `time.Network`. An empty or unknown kind then prevents startup.
- `endpoint` identifies the server or pool contacted when the provider requests the time.
- `timeout` bounds network operations. A zero value uses the upstream client's default timeout. Negative values are invalid.
