# 🪝 Webhooks (Standard Webhooks)

[← Back to README](../README.md)

The built-in HTTP webhook integration signs and verifies symmetric Standard Webhooks `v1` signatures with HMAC-SHA256. Both `module.Client` and `module.Server` use `transport.hooks`. Clients can sign outbound requests without configuring `transport.http`.

```yaml
transport:
  hooks:
    key: current
    secrets:
      current: env:WEBHOOK_SECRET_CURRENT
      previous: env:WEBHOOK_SECRET_PREVIOUS
    leeway: 30s
```

Each `secrets` value is a source string that resolves to a standard Base64-encoded shared secret, with an optional `whsec_` prefix. `hooks.Generator` produces a secret in this format. Empty resolved secrets fail startup.

Signing uses the active `key`. Verification accepts signatures from every configured secret, trying the active secret first. `Webhook-Id` identifies the message. The symmetric signature format has no signing key identifier.

For a producer that requires asymmetric `v2a` signatures or the optional endpoint verification challenge, use the corresponding API from the [upstream Standard Webhooks Go library](https://github.com/standard-webhooks/standard-webhooks/tree/main/libraries/go).

`leeway` is optional clock-skew tolerance applied to the `Webhook-Timestamp` freshness check during verification. A zero value (the default) keeps the Standard Webhooks library's fixed 5-minute freshness window; a non-zero value replaces that fixed window with this configured tolerance, matching the clock-skew `leeway` already exposed by the JWT and PASETO token verifiers. Like those, `leeway` is a Go duration string and must be a positive whole-second duration.

Inbound verification checks Standard Webhooks signatures and timestamps, but does not store or reject previously seen webhook ids. Receivers that perform non-idempotent work should deduplicate or process idempotently using `Webhook-Id` or the event id, backed by durable shared storage when running more than one receiver instance.

> [!IMPORTANT]
> CloudEvents receive routes require webhook configuration and accept only signed deliveries in structured HTTP encoding. `Receiver.Register` returns an error if webhook verification is unavailable. Binary-mode CloudEvents with `ce-*` headers are rejected before signature verification.

## Migrating an existing service

Move the entire top-level `hooks` block under `transport` in both client and server configurations. Keep the same key names, secret references and leeway. The old key no longer enables signing or verification. When hooks are disabled, the generic HTTP helpers pass requests through unsigned and unverified.

Import `github.com/alexfalkowski/go-service/v4/transport/hooks` for `hooks.Config` and `hooks.Generator`. If you read settings directly, check that `cfg.Transport` is present and use `cfg.Transport.Hooks` in place of `cfg.Hooks`.
