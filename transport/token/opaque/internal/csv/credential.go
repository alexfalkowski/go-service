package csv

import (
	"fmt"

	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/token/errors"
)

func parseCredentials(rows [][]string) (map[string]*credential, error) {
	credentials := make(map[string]*credential, len(rows))
	for i, row := range rows {
		id, subject, hash, expiry := row[0], row[1], row[2], row[3]
		if strings.IsEmpty(strings.TrimSpace(id)) || strings.IsEmpty(strings.TrimSpace(subject)) {
			return nil, fmt.Errorf("%w: opaque.registry record %d: missing ID or subject", errors.ErrInvalidConfig, i+2)
		}

		c := &credential{subject: subject, hash: strings.ToLower(hash)}
		if !strings.IsEmpty(expiry) {
			at, err := time.Parse(time.RFC3339, expiry)
			if err != nil || !strings.HasSuffix(expiry, "Z") {
				return nil, fmt.Errorf("%w: opaque.registry record %d: invalid expiry", errors.ErrInvalidConfig, i+2)
			}
			c.expiresAt = &at
		}
		credentials[id] = c
	}
	return credentials, nil
}

type credential struct {
	expiresAt *time.Time
	subject   string
	hash      string
}

func (c *credential) expired() bool {
	return c.expiresAt != nil && !time.Now().Before(*c.expiresAt)
}
