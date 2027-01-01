package csv

import (
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// NewProvider loads the registry from [os.FS.ReadSource].
// The last credential for each public ID wins.
func NewProvider(fs *os.FS, source string) (*Provider, error) {
	rows, err := readRegistry(fs, source)
	if err != nil {
		return nil, err
	}

	credentials, err := parseCredentials(rows)
	if err != nil {
		return nil, err
	}
	return &Provider{credentials: credentials}, nil
}

// Provider indexes opaque credentials by exact public ID.
type Provider struct {
	credentials map[string]*credential
}

// Get returns the subject and digest for id, or empty strings if absent or expired.
func (p *Provider) Get(id string) (subject, hash string) {
	c := p.credentials[id]
	if c == nil || c.expired() {
		return strings.Empty, strings.Empty
	}
	return c.subject, c.hash
}
