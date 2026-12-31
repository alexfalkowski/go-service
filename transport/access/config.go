package access

import (
	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/os"
)

// Config selects the policy for the embedded RBAC model.
// A nil configuration leaves protected routes and RPCs without grants.
type Config struct {
	// Policy supplies Casbin grants and role memberships as literal text,
	// a file:<path> source or an env:<name> source.
	Policy string `yaml:"policy,omitempty" json:"policy,omitempty" toml:"policy,omitempty"`
}

// IsEnabled reports whether access configuration is present.
//
// A nil receiver is considered disabled and returns false.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// GetPolicy resolves and returns the configured policy content.
//
// It delegates to [os.FS.ReadSource] with [Config.Policy] and returns any read/resolve error
// from that operation.
func (c *Config) GetPolicy(fs *os.FS) (string, error) {
	policy, err := fs.ReadSource(c.Policy)
	return bytes.String(policy), err
}
