package events

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/events"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/runtime"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/http/events/hooks"
)

// ReceiverFunc is invoked for each received CloudEvent.
//
// The provided context is the request-scoped context associated with the inbound HTTP request.
// Return nil or an ACK result when processing succeeds. Return a non-ACK result, such as a CloudEvents
// HTTP result, when the receiver needs the delivery response to report failure.
type ReceiverFunc = events.ReceiverFunc

// Receiver registers HTTP handlers that receive CloudEvents.
//
// It wires CloudEvents receive handlers onto a router and wraps them with webhook verification
// middleware (see [github.com/alexfalkowski/go-service/v4/transport/http/events/hooks]).
type Receiver struct {
	router *http.Router
	hook   *hooks.Webhook
}

// NewReceiver constructs a Receiver that registers handlers on router.
//
// Registration requires a configured webhook verifier.
func NewReceiver(router *http.Router, hook *hooks.Webhook) *Receiver {
	return &Receiver{router: router, hook: hook}
}

// Register registers a CloudEvents HTTP receive handler under path.
//
// The handler accepts signed HTTP POST requests and dispatches each verified event to receiver. The route
// bypasses transport token and access middleware because it uses webhook verification.
//
// ctx is passed through for the underlying CloudEvents constructor and does not bound the registered handler:
// it retains no construction-time context and serves every request with that request's own context. Cancel
// the server, not ctx, to stop receiving.
//
// Register returns [hooks.ErrMissingWebhook] before mounting the route if webhook verification is unavailable.
// The route requires structured HTTP encoding and rejects binary-mode CloudEvents with ce-* headers before
// signature verification.
func (r *Receiver) Register(ctx context.Context, path string, receiver ReceiverFunc) error {
	handler := events.NewReceiveHandler(ctx, func(ctx context.Context, event events.Event) (result events.Result) {
		defer func() {
			if value := recover(); value != nil {
				// CloudEvents recovers callback panics internally, so recover here to preserve
				// go-service's safe response and request-log diagnostics.
				status.RecordError(ctx, runtime.ConvertRecover(value))
				result = events.NewHTTPResult(http.StatusInternalServerError, "")
			}
		}()

		return receiver(ctx, event)
	})
	verified, err := hooks.NewHandler(r.hook, handler)
	if err != nil {
		return err
	}

	r.router.HandleRoute(strings.Join(strings.Space, http.MethodPost, path), verified, http.WithRouteAuth(auth.None))

	return nil
}
