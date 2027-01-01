package user

import (
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user/internal/htpasswd"
)

// NewProvider loads local accounts or returns nil when sessions are disabled.
// An unsupported kind or unreadable source fails startup.
func NewProvider(fs *os.FS, cfg *Config) (Provider, error) {
	if !cfg.IsEnabled() {
		return nil, nil
	}

	switch cfg.Kind {
	case "htpasswd":
		provider, err := htpasswd.NewProvider(fs, cfg.Source)
		if err != nil {
			return nil, err
		}
		return provider, nil
	default:
		return nil, errors.New("session.users: unsupported kind")
	}
}

// Provider supplies local credentials for login and session revocation.
// Implementations must support concurrent lookups.
type Provider interface {
	// Get returns the bcrypt hash for the exact name, or an empty string
	// when the account is absent or disabled.
	Get(name string) string
}
