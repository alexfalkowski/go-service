package token

import (
	"github.com/alexfalkowski/go-service/v3/token/jwt"
	"github.com/alexfalkowski/go-service/v3/token/opaque"
	"github.com/alexfalkowski/go-service/v3/token/paseto"
)

// Config configures token generation and verification for a go-service application.
//
// This type is typically embedded into a larger service configuration and consumed
// by the top-level token facade (see [NewToken]), which delegates to the
// configured token implementation.
//
// # Enablement model
//
// Enablement is modeled by presence:
//   - A nil *[Config] means "token support disabled" at the top level.
//   - When enabled, Kind must select a supported implementation and that
//     implementation's nested configuration must be present.
//
// # Selecting an implementation (Kind)
//
// Kind selects the token implementation used by the token facade. Supported kinds are:
//
//   - "jwt": JSON Web Tokens (see package token/jwt)
//   - "opaque": service-scoped bearer tokens (see package token/opaque)
//   - "paseto": PASETO v4 public tokens (see package token/paseto)
//
// The selected implementation's nested configuration must be provided in the
// corresponding field (JWT/Opaque/Paseto). HTTP routes can select a different
// kind with [github.com/alexfalkowski/go-service/v3/net/http.WithRouteAuth].
// Supply the nested configuration for each selected kind.
//
// Config validation rejects unknown Kind values. If validation is bypassed, the
// token facade treats the configuration as invalid and [Token.Generate]/[Token.Verify]
// return [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig].
type Config struct {
	// JWT configures the JWT token implementation.
	//
	// When Kind == "jwt", this configuration is consumed by token/jwt.
	JWT *jwt.Config `yaml:"jwt,omitempty" json:"jwt,omitempty" toml:"jwt,omitempty" validate:"required_if=Kind jwt"`

	// Opaque configures a provisioned client bearer or a server registry for tokens issued offline.
	Opaque *opaque.Config `yaml:"opaque,omitempty" json:"opaque,omitempty" toml:"opaque,omitempty" validate:"required_if=Kind opaque"`

	// Paseto configures the PASETO token implementation.
	//
	// When Kind == "paseto", this configuration is consumed by token/paseto.
	Paseto *paseto.Config `yaml:"paseto,omitempty" json:"paseto,omitempty" toml:"paseto,omitempty" validate:"required_if=Kind paseto"`

	// Kind selects the default token implementation.
	//
	// Supported values: "jwt", "opaque", "paseto".
	Kind string `yaml:"kind,omitempty" json:"kind,omitempty" toml:"kind,omitempty" validate:"required,oneof=jwt opaque paseto"`
}

// IsEnabled reports whether token configuration is present.
//
// A nil receiver is considered disabled and returns false. This is commonly used
// as a simple top-level enable/disable switch for token wiring.
func (c *Config) IsEnabled() bool {
	return c != nil
}
