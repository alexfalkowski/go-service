package events

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/events"
	"github.com/alexfalkowski/go-service/v4/transport/http/hooks"
)

// NewSender constructs a CloudEvents HTTP client that can sign outbound requests with the webhook hook.
//
// With a hook, each Send generates one Webhook-Id and signs each CloudEvents
// delivery attempt. Use [events.ContextWithRetriesConstantBackoff] for retries
// and configure the HTTP client to skip POST retries, which reuse the original
// signature and timestamp. A nil hook sends unsigned events.
//
// NewSender copies client for the CloudEvents SDK. The copy shares the transport,
// timeout and cookie jar. Signing and redirect restrictions are local to the sender.
// Configure the client before sharing it and keep it alive while the sender is in use.
//
// The sender uses structured CloudEvents HTTP encoding by default. Use [WithSenderEncoding] to select binary
// encoding for outbound integrations that require it.
//
// The sender follows only same-origin redirects. Cross-origin redirects are returned to the caller instead
// of being followed so webhook signatures are not minted for redirected origins.
//
// Note: the provided hook must be configured for signing use, including the expected secret and a non-nil
// id generator passed to [github.com/alexfalkowski/go-service/v4/transport/http/hooks.NewWebhook].
func NewSender(client *http.Client, hook *hooks.Webhook, opts ...SenderOption) *Sender {
	options := options(opts...)

	c := *client
	if hook != nil {
		if c.Transport == nil {
			c.Transport = http.DefaultTransport
		}
		c.Transport = hooks.NewRoundTripper(hook, c.Transport)
	}

	check := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := http.SameOriginRedirect(req, via); err != nil || check == nil {
			return err
		}
		return check(req, via)
	}

	sender := events.NewClient(&c)
	return &Sender{client: sender, encoding: options.encoding, hook: hook}
}

// Sender wraps a CloudEvents client and sends outbound events using its configured HTTP encoding.
type Sender struct {
	client   events.Client
	hook     *hooks.Webhook
	encoding SenderEncoding
}

// Send transmits event using the configured CloudEvents HTTP encoding.
//
// ctx must carry the destination URL set via
// [github.com/alexfalkowski/go-service/v4/net/http/events.ContextWithTarget]: Sender has no per-call target
// parameter, so a ctx without a target makes Send fail immediately with a "not initialized" protocol error
// rather than issuing a request.
func (s *Sender) Send(ctx context.Context, event events.Event) events.Result {
	if s.hook != nil {
		ctx = hooks.WithWebhookID(ctx, s.hook.GenerateID())
	}

	if s.encoding == SenderEncodingBinary {
		return events.SendBinary(ctx, s.client, event)
	}

	return events.SendStructured(ctx, s.client, event)
}
