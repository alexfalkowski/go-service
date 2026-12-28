package http

import (
	server "github.com/alexfalkowski/go-service/v4/config/server"
	"github.com/alexfalkowski/go-service/v4/net/http/content/stream"
	net "github.com/alexfalkowski/go-service/v4/net/server"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
)

// Config configures the HTTP transport stack.
//
// It embeds the shared server-side transport configuration, which includes common fields such as:
//
//   - Address binding
//   - TLS configuration
//   - Low-level server options
//
// Timeout is a unary request execution budget. When write_timeout is omitted,
// non-streaming responses have until [time.DefaultTimeout] after the request deadline to finish writing.
// An explicit write_timeout sets the socket write limit from the start of the request.
//
// This config is typically nested under the top-level `transport.Config` and is used by constructors
// such as [NewServer] to decide whether the HTTP transport should be wired.
//
// The struct tags are compatible with the repository's config decoder (YAML/JSON/TOML).
type Config struct {
	// Session configures local MVC accounts and optional browser sessions independently of bearer authentication.
	Session *session.Config `yaml:"session,omitempty" json:"session,omitempty" toml:"session,omitempty"`

	// Config supplies common listener and authentication settings.
	server.Config `yaml:",inline" json:",inline" toml:",inline"`

	// Timeout bounds non-streaming request execution.
	//
	// In config files it is encoded as a Go duration string (for example "30s", "5m").
	// A zero value applies [time.DefaultTimeout]. Negative values are invalid.
	Timeout time.Duration `yaml:"timeout,omitempty" json:"timeout,omitempty" toml:"timeout,omitempty" validate:"gte=0"`
}

// IsEnabled reports whether the HTTP transport is enabled.
//
// It returns false when the receiver is nil, which allows config to be omitted entirely to disable the
// HTTP transport stack. A present config is enabled even when none of the embedded shared server fields
// are set (for example when only `timeout` is set), in which case the shared defaults apply, such as the
// `tcp://:8080` address.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// GetTimeout returns the configured unary request execution timeout.
//
// A nil receiver or a non-positive value falls back to [time.DefaultTimeout].
func (c *Config) GetTimeout() time.Duration {
	if c == nil || c.Timeout <= 0 {
		return time.DefaultTimeout
	}

	return c.Timeout
}

// GetWriteGrace returns the extra time to write a response after the unary deadline.
// An explicit write_timeout, including zero, leaves the server's write deadline unchanged.
func (c *Config) GetWriteGrace() time.Duration {
	if c != nil {
		if _, ok := c.Options["write_timeout"]; ok {
			return 0
		}
	}

	return time.DefaultTimeout
}

// GetReadTimeout returns the configured streaming read timeout. The
// "read_timeout" option overrides the lower-level [time.DefaultTimeout].
func (c *Config) GetReadTimeout() time.Duration {
	if c == nil {
		return time.DefaultTimeout
	}

	return c.Options.NonNegativeDuration("read_timeout", time.DefaultTimeout)
}

// GetWriteTimeout returns the configured streaming write timeout. The
// "write_timeout" option overrides the lower-level [time.DefaultTimeout].
func (c *Config) GetWriteTimeout() time.Duration {
	if c == nil {
		return time.DefaultTimeout
	}

	return c.Options.NonNegativeDuration("write_timeout", time.DefaultTimeout)
}

// newStreamOptions shares the HTTP server's limits and drain signal across REST and RPC streams.
func newStreamOptions(cfg *Config, drain *net.Drain) stream.Options {
	if !cfg.IsEnabled() {
		return stream.Options{}
	}

	return stream.Options{
		ReadTimeout:    cfg.GetReadTimeout(),
		WriteTimeout:   cfg.GetWriteTimeout(),
		MaxReceiveSize: cfg.GetMaxReceiveSize(),
		Drain:          drain.Done(),
	}
}
