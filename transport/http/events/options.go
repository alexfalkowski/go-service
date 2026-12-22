package events

// SenderEncoding selects the CloudEvents HTTP encoding used by a sender.
type SenderEncoding uint8

// SenderEncodingStructured sends CloudEvents using structured HTTP encoding.
const SenderEncodingStructured SenderEncoding = 0

// SenderEncodingBinary sends CloudEvents using binary HTTP encoding.
const SenderEncodingBinary SenderEncoding = 1

// SenderOption configures a CloudEvents HTTP sender.
//
// Sender options select the CloudEvents HTTP encoding.
type SenderOption interface {
	apply(opts *senderOptions)
}

type senderOptions struct {
	encoding SenderEncoding
}

type senderOptionFunc func(*senderOptions)

func (f senderOptionFunc) apply(o *senderOptions) {
	f(o)
}

// WithSenderEncoding configures the CloudEvents HTTP encoding used when sending events.
//
// The default is [SenderEncodingStructured].
// Webhook-protected go-service receivers require structured encoding and reject binary-mode CloudEvents.
func WithSenderEncoding(encoding SenderEncoding) SenderOption {
	return senderOptionFunc(func(o *senderOptions) {
		o.encoding = encoding
	})
}

func options(opts ...SenderOption) *senderOptions {
	resolved := &senderOptions{}
	for _, o := range opts {
		o.apply(resolved)
	}

	return resolved
}
