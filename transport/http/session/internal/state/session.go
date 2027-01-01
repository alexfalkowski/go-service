package state

import (
	"crypto/sha256"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/encoding/json"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
)

// NewSession fixes the lifetime and binds an authenticated session to its current account.
func NewSession(subject, proof string, lifetime time.Duration, users user.Provider) *Session {
	s := &Session{Subject: subject, CSRF: proof, ExpiresAt: time.Now().Add(lifetime.Duration())}
	if !strings.IsEmpty(subject) {
		s.Credential = sha256.Sum256(strings.Bytes(s.passwordHash(users)))
	}
	return s
}

// Decode returns nil for malformed, expired or revoked sessions.
func Decode(key, data string, users user.Provider) *Session {
	s := &Session{Key: key}
	if err := json.Unmarshal(strings.Bytes(data), s); err != nil || strings.IsEmpty(s.CSRF) || !time.Now().Before(s.ExpiresAt) {
		return nil
	}

	if !strings.IsEmpty(s.Subject) {
		hash := s.passwordHash(users)
		if strings.IsEmpty(hash) || s.Credential != sha256.Sum256(strings.Bytes(hash)) {
			return nil
		}
	}
	return s
}

// Session holds the state associated with a browser session ID.
type Session struct {
	// Key comes from the cookie and stays out of the stored value.
	Key string `json:"-"`
	// ExpiresAt is fixed when the cookie is issued.
	ExpiresAt time.Time
	// Subject is empty until login.
	Subject string
	// CSRF is the proof associated with this cookie.
	CSRF string
	// Credential identifies the resolved password hash at login.
	Credential [sha256.Size]byte
}

// Encode returns the JSON value for the session store.
func (s *Session) Encode() (string, error) {
	data, err := json.Marshal(s)
	return bytes.String(data), err
}

// Deadline caps the next idle deadline at the session's absolute expiry.
func (s *Session) Deadline(idleTimeout time.Duration) time.Time {
	deadline := time.Now().Add(idleTimeout.Duration())
	if deadline.After(s.ExpiresAt) {
		return s.ExpiresAt
	}
	return deadline
}

func (s *Session) passwordHash(users user.Provider) string {
	return users.Get(strings.TrimPrefix(s.Subject, "user:"))
}
