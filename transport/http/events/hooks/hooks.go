package hooks

import (
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/http/hooks"
)

// ErrBinaryEncoding is returned when a webhook-protected event uses binary HTTP encoding.
var ErrBinaryEncoding = errors.New("events: binary encoding is not supported for webhooks")

// ErrMissingWebhook is returned when an event receiver lacks a webhook verifier.
var ErrMissingWebhook = errors.New("events: missing webhook verifier")

// Webhook is an alias for [github.com/alexfalkowski/go-service/v4/transport/http/hooks.Webhook].
//
// It is re-exported from this package to provide a CloudEvents-focused import path while still using the
// shared webhook implementation.
type Webhook = hooks.Webhook

// NewHandler constructs an HTTP handler that verifies webhook signatures before invoking handler.
//
// The returned handler wraps handler and applies the webhook verification middleware first. If signature
// verification fails, the request is rejected and handler is not invoked.
//
// Replay protection is intentionally left to the wrapped handler; use the Webhook-Id or CloudEvent id to
// deduplicate or process idempotently when duplicate valid deliveries would be unsafe.
//
// Webhook-protected CloudEvents must use structured HTTP encoding. Binary-mode CloudEvents that carry
// ce-* headers are rejected with [ErrBinaryEncoding] before signature verification.
//
// If webhook verification is unavailable, NewHandler returns [ErrMissingWebhook].
func NewHandler(hook *Webhook, next http.Handler) (*Handler, error) {
	if !hook.IsEnabled() {
		return nil, ErrMissingWebhook
	}

	return &Handler{handler: hooks.NewHandler(hook), next: next}, nil
}

// Handler wraps an [http.Handler] and applies webhook verification middleware.
type Handler struct {
	handler *hooks.Handler
	next    http.Handler
}

// ServeHTTP verifies the webhook signature and then delegates to the wrapped handler.
//
// If verification fails, the underlying middleware writes an HTTP error response and does not call the wrapped
// handler.
//
// Replay protection:
// The underlying middleware verifies the signature and timestamp but does not persist seen webhook ids. The
// wrapped handler is responsible for idempotency or deduplication.
//
// Encoding:
// Binary-mode CloudEvents that carry ce-* headers are rejected with [ErrBinaryEncoding] before signature
// verification. Use structured HTTP encoding for webhook-protected CloudEvents.
func (h *Handler) ServeHTTP(resp http.ResponseWriter, req *http.Request) {
	if hasBinaryHeaders(req.Header) {
		_ = status.WriteError(req.Context(), resp, status.BadRequestError(ErrBinaryEncoding))
		return
	}

	h.handler.ServeHTTP(resp, req, h.next.ServeHTTP)
}

func hasBinaryHeaders(header http.Header) bool {
	for key := range header {
		if strings.HasPrefix(strings.ToLower(key), "ce-") {
			return true
		}
	}

	return false
}
