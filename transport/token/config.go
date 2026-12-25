package token

import (
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/token/jwt"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
	"github.com/alexfalkowski/go-service/v4/transport/token/paseto"
)

// Config supplies credentials for token generation and verification.
// Configure one or more implementations. HTTP routes, gRPC policies and
// outbound generators select a kind explicitly. Omit the block to disable tokens.
type Config struct {
	// JWT configures the JWT token implementation.
	JWT *jwt.Config `yaml:"jwt,omitempty" json:"jwt,omitempty" toml:"jwt,omitempty" validate:"required_without_all=Opaque Paseto"`

	// Opaque configures a provisioned client bearer or a server registry for tokens issued offline.
	Opaque *opaque.Config `yaml:"opaque,omitempty" json:"opaque,omitempty" toml:"opaque,omitempty"`

	// Paseto configures the PASETO token implementation.
	Paseto *paseto.Config `yaml:"paseto,omitempty" json:"paseto,omitempty" toml:"paseto,omitempty"`
}

// IsEnabled reports whether token configuration is present.
//
// A nil receiver is considered disabled and returns false. This is commonly used
// as a simple top-level enable/disable switch for token wiring.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// Kinds returns the token kinds with settings. A nil config has no kinds.
func (c *Config) Kinds() []auth.Kind {
	if c == nil {
		return nil
	}

	var kinds []auth.Kind
	if c.JWT != nil {
		kinds = append(kinds, auth.JWT)
	}
	if c.Opaque != nil {
		kinds = append(kinds, auth.Opaque)
	}
	if c.Paseto != nil {
		kinds = append(kinds, auth.Paseto)
	}
	return kinds
}
