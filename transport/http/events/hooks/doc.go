// Package hooks provides CloudEvents-specific HTTP webhook middleware for go-service.
//
// This package re-exports the generic HTTP webhook transport wrapper under a CloudEvents-focused import path
// and provides a small adapter that wraps a standard `http.Handler`.
//
// Webhook verification is required. [NewHandler] returns [ErrMissingWebhook] when the verifier is unavailable.
//
// Encoding:
// Webhook-protected CloudEvents must use structured HTTP encoding. Binary-mode CloudEvents that carry
// ce-* headers are rejected with [ErrBinaryEncoding] before signature verification.
//
// Replay protection:
// This adapter uses [github.com/alexfalkowski/go-service/v4/transport/http/hooks] verification, which validates the signature and timestamp but does
// not keep replay state. CloudEvents handlers that perform non-idempotent work must deduplicate or process
// idempotently using the Webhook-Id or CloudEvent id.
package hooks
