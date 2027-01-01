# 🪝 Webhooks (Standard Webhooks)

[← Back to README](../README.md)

Configure `transport.hooks` on both the sender and receiver to exchange signed [Standard Webhooks](https://github.com/standard-webhooks/standard-webhooks) deliveries. Use `module.Client` for a sending command or `module.Server` for a service. A sender can sign requests without opening an HTTP listener.

Set `WEBHOOK_SECRET_CURRENT` to a shared secret encoded with standard Base64, optionally prefixed with `whsec_`. The example keeps a previous key during rotation. For a first deployment, omit the `previous` entry. Empty secrets fail startup.

```yaml
transport:
  hooks:
    key: current
    secrets:
      current: env:WEBHOOK_SECRET_CURRENT
      previous: env:WEBHOOK_SECRET_PREVIOUS
    leeway: 30s
```

## Send and receive deliveries

For [CloudEvents](transport.md), register the receive route with the injected `*events.Receiver`. The route requires webhook configuration and signed deliveries in structured HTTP encoding. Binary-mode events with `ce-*` headers are rejected.

For other HTTP integrations, request `*hooks.Webhook` from `transport/http/hooks` in your component's constructor. Sign the final request body before sending it and verify the original body before processing a delivery. Check for `Webhook-Id`, `Webhook-Timestamp` and `Webhook-Signature` on an outbound test request.

> [!IMPORTANT]
> With hooks disabled, generic HTTP requests pass through unsigned and unverified. If your integration requires signatures, check `webhook.IsEnabled()` during setup and fail startup if it is false.

The default freshness window is five minutes. Set `leeway` to a positive whole-second duration to replace it. For example, `30s` allows 30 seconds of clock skew. Check the clocks on both sides if valid signatures fail after tightening the window.

A delivery can pass verification more than once. Before performing work such as charging an account, deduplicate by `Webhook-Id` or event ID. Use durable storage shared by every receiver replica.

## Rotate a shared secret

Every instance loads its secrets at startup. Even a service that only receives deliveries needs a `transport.hooks.key` that names an entry in `transport.hooks.secrets`. Removing the selected entry prevents startup.

1. Add the new secret alongside the old one on every receiver. Keep the old key selected and restart all receiver replicas. Confirm that each accepts a test delivery signed with the new secret before switching any sender.
2. Add the new secret to any senders that still have only the old one. Set `transport.hooks.key` to the new entry on **both senders and receivers**. Keep both secrets configured. Restart every affected instance and confirm that deliveries succeed.
3. Once every sender has switched and outstanding deliveries have completed, remove the old entry from `secrets`. Restart the affected instances and check that receivers accept the new signature and reject the old one.

The built-in integration uses symmetric `v1` signatures (HMAC-SHA256). Use `Webhook-Id` to identify a delivery. The signature carries no key ID. For asymmetric `v2a` signatures or the optional endpoint verification challenge, see the [Standard Webhooks Go library](https://github.com/standard-webhooks/standard-webhooks/tree/main/libraries/go).

## Migrating an existing service

Move the entire top-level `hooks` block under `transport` in both client and server configurations. Keep the same key names, secret references and leeway. The old key no longer enables signing or verification. After deployment, check that a valid delivery succeeds and that the receiver rejects a delivery with an invalid signature.
