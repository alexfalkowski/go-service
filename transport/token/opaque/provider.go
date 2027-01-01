package opaque

import (
	"fmt"

	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport/token/errors"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque/internal/csv"
)

// NewProvider loads the server registry or returns nil when no registry is configured.
// An unsupported kind, unreadable source or invalid record fails startup.
func NewProvider(fs *os.FS, cfg *RegistryConfig) (Provider, error) {
	if cfg == nil {
		return nil, nil
	}

	if !validSource(cfg.Source) {
		return nil, fmt.Errorf("%w: opaque.registry: invalid source", errors.ErrInvalidConfig)
	}

	switch cfg.Kind {
	case "csv":
		provider, err := csv.NewProvider(fs, cfg.Source)
		if err != nil {
			return nil, err
		}
		return provider, nil
	default:
		return nil, fmt.Errorf("%w: opaque.registry: unsupported kind", errors.ErrInvalidConfig)
	}
}

// Provider supplies opaque credentials for concurrent verification.
type Provider interface {
	// Get returns the subject and hexadecimal SHA-256 digest for the exact ID.
	// Both values are empty when the credential is absent or expired.
	Get(id string) (subject, hash string)
}
