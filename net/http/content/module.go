package content

import (
	"github.com/alexfalkowski/go-service/v4/net/http/content/stream"
	"github.com/alexfalkowski/go-service/v4/net/http/content/unary"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module provides [unary.Content], [stream.Content] and [Content] using the
// application's encoder registries and shared buffer pool.
var Module = signal.Module(
	signal.Constructor(unary.NewContent),
	signal.Constructor(stream.NewContent),
	signal.Constructor(NewContent),
)
