package session

import "github.com/alexfalkowski/go-service/v4/transport/http/session/user"

// Config configures password verification for MVC login actions.
type Config struct {
	// Users lists local accounts with unique names. An empty list accepts no credentials.
	// Each entry must be a non-nil account.
	Users user.Users `yaml:"users" json:"users" toml:"users" validate:"required,unique=Name,dive,required"`
}

// IsEnabled reports whether local MVC accounts are configured.
func (c *Config) IsEnabled() bool {
	return c != nil
}
