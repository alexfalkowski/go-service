package session

import (
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
)

// Config configures local MVC accounts and optional server-side sessions.
type Config struct {
	// Store enables browser sessions. Omit it for password verification alone.
	Store *driver.Config `yaml:"store,omitempty" json:"store,omitempty" toml:"store,omitempty"`

	// Users lists local accounts with unique names. An empty list accepts no credentials.
	// Each entry must be a non-nil account.
	Users user.Users `yaml:"users" json:"users" toml:"users" validate:"required,unique=Name,dive,required"`

	// IdleTimeout limits inactivity between verified requests.
	IdleTimeout time.Duration `yaml:"idle_timeout,omitempty" json:"idle_timeout,omitempty" toml:"idle_timeout,omitempty" validate:"required_with=Store,omitempty,gt=0"`

	// Lifetime limits the total duration of a session, regardless of activity.
	Lifetime time.Duration `yaml:"lifetime,omitempty" json:"lifetime,omitempty" toml:"lifetime,omitempty" validate:"required_with=Store,omitempty,gt=0"`
}

// IsEnabled reports whether local MVC accounts are configured.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// GetInitialTTL returns the shorter of the idle timeout and the session lifetime.
func (c *Config) GetInitialTTL() time.Duration {
	return min(c.IdleTimeout, c.Lifetime)
}
