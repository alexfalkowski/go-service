// Package hooks signs and verifies HTTP requests using Standard Webhooks.
//
// Configure transport.hooks.secrets and select the signing key with transport.hooks.key. Receivers accept signatures from any configured secret.
// CloudEvents receive routes require webhook verification. Without a configured webhook, the generic HTTP signing and verification helpers pass requests through unchanged.
//
// The helpers buffer request bodies so handlers can still read them after verification.
// Set transport.http.max_receive_size to bound incoming requests and limit outgoing payloads before sending them.
//
// Verification checks the signature and timestamp. Deduplicate non-idempotent deliveries by Webhook-Id or event ID in durable storage shared across replicas.
package hooks
