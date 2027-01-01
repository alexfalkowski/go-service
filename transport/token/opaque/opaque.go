package opaque

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/encoding/base64"
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
	token "github.com/alexfalkowski/go-service/v4/transport/token/errors"
)

// NewToken creates an opaque token generator and verifier. A nil cfg disables support.
// Clients use fs to read their bearer. Servers use provider and name for verification.
func NewToken(cfg *Config, fs *os.FS, provider Provider, name env.Name) *Token {
	if !cfg.IsEnabled() {
		return nil
	}

	return &Token{cfg: cfg, fs: fs, provider: provider, prefix: strings.Concat(name.String(), "_")}
}

// Token sends provisioned credentials and verifies service-scoped bearer tokens.
type Token struct {
	provider Provider
	cfg      *Config
	fs       *os.FS
	prefix   string
}

// Generate reads the provisioned bearer on each call. The registry assigns the
// subject and opaque credentials have no per-request audience.
//
// Treat the returned bytes as read-only. Clone the slice before modifying it.
func (t *Token) Generate(_, _ string) ([]byte, error) {
	if t == nil || strings.IsEmpty(t.cfg.Bearer) {
		return nil, token.ErrInvalidConfig
	}
	return t.cfg.GetBearer(t.fs)
}

// Verify returns the configured subject for an active token scoped to this service.
// Verification failures return [token.ErrInvalidMatch] and an empty subject.
func (t *Token) Verify(raw []byte, _ string) (string, error) {
	if t == nil {
		return strings.Empty, token.ErrInvalidConfig
	}

	bearer := bytes.String(raw)
	if t.provider == nil || !strings.HasPrefix(bearer, t.prefix) {
		return strings.Empty, token.ErrInvalidMatch
	}

	id, secret, ok := strings.Cut(bearer[len(t.prefix):], "_")
	if !ok {
		return strings.Empty, token.ErrInvalidMatch
	}

	subject, hash := t.provider.Get(id)
	if strings.IsEmpty(hash) {
		return strings.Empty, token.ErrInvalidMatch
	}

	var decoded [32]byte
	if err := base64.DecodeRawURL(decoded[:], secret); err != nil {
		return strings.Empty, token.ErrInvalidMatch
	}

	if subtle.ConstantTimeCompare(strings.Bytes(hash), strings.Bytes(hashToken(bearer))) != 1 {
		return strings.Empty, token.ErrInvalidMatch
	}
	return subject, nil
}

func hashToken(bearer string) string {
	digest := sha256.Sum256(strings.Bytes(bearer))
	return hex.EncodeToString(digest[:])
}
