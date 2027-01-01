package htpasswd

import (
	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// NewProvider loads htpasswd records using [os.FS.ReadSource].
// The last record for each name wins.
func NewProvider(fs *os.FS, source string) (*Provider, error) {
	data, err := fs.ReadSource(source)
	if err != nil {
		return nil, errors.New("session.users: cannot read source")
	}

	users := make(map[string]string)
	for record := range strings.SplitSeq(bytes.String(data), "\n") {
		name, hash, ok := strings.CutColon(record)
		if !ok {
			continue
		}
		users[name] = hash
	}

	return &Provider{users: users}, nil
}

// Provider indexes bcrypt hashes by exact username.
type Provider struct {
	users map[string]string
}

// Get returns the password hash for name, or an empty string for an unknown account.
func (p *Provider) Get(name string) string {
	return p.users[name]
}
