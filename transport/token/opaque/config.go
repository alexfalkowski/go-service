package opaque

import (
	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/net/header"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/token/errors"
)

// Config configures an outbound bearer credential and inbound token verification.
type Config struct {
	// Registry selects the server token source. An empty registry accepts no tokens.
	Registry *RegistryConfig `yaml:"registry,omitempty" json:"registry,omitempty" toml:"registry,omitempty" validate:"required_without=Bearer,omitnil"`

	// Bearer is the client credential source (env:NAME or file:<path>), without the Bearer scheme.
	Bearer string `yaml:"bearer,omitempty" json:"bearer,omitempty" toml:"bearer,omitempty"`
}

// IsEnabled reports whether opaque token configuration is present.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// GetBearer reads the provisioned credential with [os.FS.ReadSource] on each call.
// Empty values, whitespace and invalid metadata bytes are rejected without disclosing the value.
func (c *Config) GetBearer(fs *os.FS) ([]byte, error) {
	bearer, err := fs.ReadSource(c.Bearer)
	if err != nil {
		return nil, err
	}

	value := bytes.String(bearer)
	if strings.IsEmpty(value) || strings.Contains(value, strings.Space) || !header.ValidMetadataValue(value) {
		return nil, errors.ErrInvalidConfig
	}

	return bearer, nil
}

// RegistryConfig selects the source of the opaque token registry loaded at startup.
type RegistryConfig struct {
	// Kind selects the CSV format with header id,subject,hash,expires_at.
	Kind string `yaml:"kind" json:"kind" toml:"kind" validate:"required,oneof=csv"`

	// Source references the registry via file:<path> or env:<name>.
	Source string `yaml:"source" json:"source" toml:"source" validate:"required,opaque_registry"`
}
