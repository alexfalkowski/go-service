package opaque

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/net/header"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-service/v3/token/errors"
)

// Config configures an outbound bearer credential and inbound token verification.
type Config struct {
	// Bearer is the client credential source (env:NAME or file:<path>), without the Bearer scheme.
	Bearer string `yaml:"bearer,omitempty" json:"bearer,omitempty" toml:"bearer,omitempty"`

	// Tokens is required when verification is enabled. An empty list accepts no tokens.
	Tokens Tokens `yaml:"tokens" json:"tokens" toml:"tokens" validate:"required_without=Bearer,omitnil,opaque_tokens"`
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

// Tokens keeps the configured records in order so duplicate IDs survive decoding.
type Tokens []TokenConfig

// Get returns the token with id, or nil if it is unknown.
func (ts Tokens) Get(id string) *TokenConfig {
	for i := range ts {
		token := &ts[i]
		if token.ID == id {
			return token
		}
	}
	return nil
}

// Validate checks the required fields and rejects duplicate IDs at startup.
func (ts Tokens) Validate() error {
	if ts == nil {
		return fmt.Errorf("%w: opaque.tokens is required", errors.ErrInvalidConfig)
	}

	seen := make(map[string]bool, len(ts))
	for i, t := range ts {
		if strings.IsAnyEmpty(strings.TrimSpace(t.ID), strings.TrimSpace(t.Subject)) {
			return fmt.Errorf("%w: opaque.tokens[%d] requires id and subject", errors.ErrInvalidConfig, i)
		}

		if strings.Contains(t.ID, "_") || seen[t.ID] {
			return fmt.Errorf("%w: invalid or duplicate opaque.tokens[%d].id", errors.ErrInvalidConfig, i)
		}

		if len(t.Hash) != sha256.Size {
			return fmt.Errorf("%w: invalid opaque.tokens[%d].hash", errors.ErrInvalidConfig, i)
		}

		seen[t.ID] = true
	}
	return nil
}

// TokenConfig binds an opaque token to the identity returned by [Token.Verify].
type TokenConfig struct {
	// ExpiresAt is the optional instant when the token stops working.
	// Store it in UTC as an RFC 3339 timestamp ending in Z.
	ExpiresAt *time.Time `yaml:"expires_at,omitempty" json:"expires_at,omitempty" toml:"expires_at,omitempty"`

	// ID is the unique, underscore-free ID supplied to [Token.Generate].
	ID string `yaml:"id" json:"id" toml:"id"`

	// Subject is the identity to return on successful verification.
	Subject string `yaml:"subject" json:"subject" toml:"subject"`

	// Hash is the SHA-256 digest of the complete bearer token.
	Hash Digest `yaml:"hash" json:"hash" toml:"hash"`
}

// Digest holds the decoded bytes of a hex-encoded SHA-256 digest.
type Digest []byte

// UnmarshalText decodes a digest without including invalid input in errors.
func (d *Digest) UnmarshalText(text []byte) error {
	digest, err := hex.DecodeString(string(text))
	if err != nil || len(digest) != sha256.Size {
		return fmt.Errorf("%w: invalid opaque token hash", errors.ErrInvalidConfig)
	}

	*d = digest
	return nil
}

// MarshalText returns the hexadecimal form used in service configuration.
func (d Digest) MarshalText() ([]byte, error) {
	return hex.AppendEncode(nil, d), nil
}
