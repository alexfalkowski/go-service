package grpc

import (
	"github.com/alexfalkowski/go-service/v3/config/server"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Config configures the gRPC transport stack.
//
// It embeds the shared server-side transport configuration, which includes common fields such as:
//
//   - Address binding
//   - TLS configuration
//   - Low-level server options
//
// Timeout is a unary RPC execution budget. Connection and keepalive lifetimes
// are configured independently through the low-level options.
//
// This config is typically nested under the top-level `transport.Config` and is used by constructors
// such as [NewServer] to decide whether the gRPC transport should be wired.
//
// The struct tags are compatible with the repository's config decoder (YAML/JSON/TOML).
type Config struct {
	// Every configured opaque verifier needs a registry, even under a signed default.
	server.Config `yaml:",inline" json:",inline" toml:",inline" validate:"excluded_if=Token.Opaque.Tokens nil"`

	// Timeout bounds unary RPC execution.
	//
	// In config files it is encoded as a Go duration string (for example "30s", "5m").
	// A zero value applies [time.DefaultTimeout]. Negative values are invalid.
	Timeout time.Duration `yaml:"timeout,omitempty" json:"timeout,omitempty" toml:"timeout,omitempty" validate:"gte=0"`
}

// IsEnabled reports whether the gRPC transport is enabled.
//
// It returns false when the receiver is nil, which allows config to be omitted entirely to disable the
// gRPC transport stack. A present config is enabled even when none of the embedded shared server fields
// are set (for example when only `timeout` is set), in which case the shared defaults apply, such as the
// `tcp://:9090` address.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// GetTimeout returns the configured unary RPC execution timeout.
//
// A nil receiver or a non-positive value falls back to [time.DefaultTimeout].
func (c *Config) GetTimeout() time.Duration {
	if c == nil || c.Timeout <= 0 {
		return time.DefaultTimeout
	}

	return c.Timeout
}
