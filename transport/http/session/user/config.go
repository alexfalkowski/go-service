package user

import (
	"fmt"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/crypto/bcrypt"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/runtime"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// Users preserves duplicate names and null entries for configuration validation.
// Pointers keep the YAML decoder from silently dropping null entries.
type Users []*Config

// Get returns the password hash for name, or an empty string for an unknown user.
// Before [Users.Secrets] runs it returns the configured source.
func (us Users) Get(name string) string {
	for _, u := range us {
		if u.Name == name {
			return u.PasswordHash
		}
	}
	return strings.Empty
}

// Secrets resolves password hashes in place. If an account fails validation,
// earlier accounts retain their resolved hashes.
func (us Users) Secrets(fs *os.FS) error {
	for i, u := range us {
		hash, err := u.GetPasswordHash(fs)
		if err != nil {
			return fmt.Errorf("session.users[%d].password_hash: %w", i, err)
		}
		u.PasswordHash = bytes.String(hash)
	}
	return nil
}

// MustSecrets resolves the password hashes and panics on failure during startup.
func (us Users) MustSecrets(fs *os.FS) {
	runtime.Must(us.Secrets(fs))
}

// Config configures a manually provisioned MVC account.
type Config struct {
	// Name identifies the user and forms the subject "user:<name>".
	Name string `yaml:"name" json:"name" toml:"name" validate:"notblank"`

	// PasswordHash is a bcrypt hash source. After [Users.Secrets] succeeds it holds the hash.
	PasswordHash string `yaml:"password_hash" json:"password_hash" toml:"password_hash" validate:"required"`
}

// GetPasswordHash reads the password hash with [os.FS.ReadSource] and checks
// that its cost is at least [bcrypt.DefaultCost]. Treat the returned bytes as read-only.
func (c *Config) GetPasswordHash(fs *os.FS) ([]byte, error) {
	hash, err := fs.ReadSource(c.PasswordHash)
	if err != nil {
		return nil, errors.New("cannot read password hash")
	}

	cost, err := bcrypt.Cost(hash)
	if err != nil || cost < bcrypt.DefaultCost {
		return nil, errors.New("invalid bcrypt hash")
	}
	return hash, nil
}
