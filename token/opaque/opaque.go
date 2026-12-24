package opaque

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"

	"github.com/alexfalkowski/go-service/v3/crypto/rand"
	"github.com/alexfalkowski/go-service/v3/encoding/base64"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	token "github.com/alexfalkowski/go-service/v3/token/errors"
)

// NewToken scopes opaque tokens to name. A nil cfg disables token support.
// The framework checks [Tokens.Validate] during config validation and resolves
// [Tokens.Secrets] during transport setup. Direct callers must complete both
// steps before constructing a verifier.
func NewToken(cfg *Config, name env.Name) *Token {
	if !cfg.IsEnabled() {
		return nil
	}

	return &Token{cfg: cfg, prefix: strings.Concat(name.String(), "_")}
}

// Token issues opaque credentials offline, reads provisioned bearers and verifies them against a registry.
type Token struct {
	cfg    *Config
	prefix string
}

// Bearer reads the provisioned client credential on each call.
func (t *Token) Bearer(fs *os.FS) ([]byte, error) {
	return t.cfg.GetBearer(fs)
}

// Generate issues a bearer token and its hex-encoded SHA-256 registry digest.
// Offline callers supply the public token ID and a generator backed by [rand.NewReader].
// A nil generator returns [token.ErrInvalidConfig]. The registry assigns the subject.
// Use bearer-compatible names and IDs. Choose an underscore-free ID so the
// verifier can locate the secret. Deliver the bearer token securely and store
// only the digest in the registry.
func (t *Token) Generate(id string, rng *rand.Generator) (bearer, hash string, err error) {
	if rng == nil {
		return strings.Empty, strings.Empty, token.ErrInvalidConfig
	}

	secret, err := rng.GenerateBytes(32)
	if err != nil {
		return strings.Empty, strings.Empty, err
	}

	bearer = strings.Concat(t.prefix, id, "_", base64.EncodeRawURL(secret))
	return bearer, hashToken(bearer), nil
}

// Verify returns the configured subject for an active token scoped to this service.
// Verification failures return [token.ErrInvalidMatch] and an empty subject.
func (t *Token) Verify(bearer string) (string, error) {
	if !strings.HasPrefix(bearer, t.prefix) {
		return strings.Empty, token.ErrInvalidMatch
	}

	id, secret, ok := strings.Cut(bearer[len(t.prefix):], "_")
	if !ok {
		return strings.Empty, token.ErrInvalidMatch
	}

	configured := t.cfg.Tokens.Get(id)
	if configured == nil || (configured.ExpiresAt != nil && !time.Now().Before(*configured.ExpiresAt)) {
		return strings.Empty, token.ErrInvalidMatch
	}

	var decoded [32]byte
	if err := base64.DecodeRawURL(decoded[:], secret); err != nil {
		return strings.Empty, token.ErrInvalidMatch
	}

	if subtle.ConstantTimeCompare(strings.Bytes(configured.Hash), strings.Bytes(hashToken(bearer))) != 1 {
		return strings.Empty, token.ErrInvalidMatch
	}
	return configured.Subject, nil
}

func hashToken(bearer string) string {
	digest := sha256.Sum256(strings.Bytes(bearer))
	return hex.EncodeToString(digest[:])
}
