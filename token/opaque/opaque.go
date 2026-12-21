package opaque

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/crypto/rand"
	"github.com/alexfalkowski/go-service/v3/encoding/base64"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	token "github.com/alexfalkowski/go-service/v3/token/errors"
)

// Generate issues a bearer token and its hex-encoded SHA-256 registry digest.
// Pass the target service's name and a generator backed by [rand.NewReader].
// Use bearer-compatible names and IDs. Choose an underscore-free ID so the
// verifier can locate the secret. Deliver the bearer token securely and store
// only the digest in the registry.
func Generate(name env.Name, id string, gen *rand.Generator) (bearer, hash string, err error) {
	secret, err := gen.GenerateBytes(32)
	if err != nil {
		return strings.Empty, strings.Empty, err
	}

	bearer = strings.Concat(name.String(), "_", id, "_", base64.EncodeRawURL(secret))
	digest := sha256.Sum256(strings.Bytes(bearer))
	return bearer, hex.EncodeToString(digest[:]), nil
}

// NewVerifier scopes verification to name. A nil cfg disables the verifier.
// The server calls [Tokens.Validate] during config projection. Direct callers
// must call it successfully before constructing a verifier.
func NewVerifier(cfg *Config, name env.Name) *Verifier {
	if !cfg.IsEnabled() {
		return nil
	}

	return &Verifier{cfg: cfg, prefix: strings.Concat(name.String(), "_")}
}

// Verifier checks opaque tokens against the service configuration.
type Verifier struct {
	cfg    *Config
	prefix string
}

// Verify returns the configured subject for an active token. Opaque tokens
// are service-scoped and carry no request audience, so Verify ignores the audience argument.
// Verification failures return [token.ErrInvalidMatch] and an empty subject.
func (v *Verifier) Verify(tkn []byte, _ string) (string, error) {
	bearer := bytes.String(tkn)
	if !strings.HasPrefix(bearer, v.prefix) {
		return strings.Empty, token.ErrInvalidMatch
	}

	id, secret, ok := strings.Cut(bearer[len(v.prefix):], "_")
	if !ok {
		return strings.Empty, token.ErrInvalidMatch
	}

	configured := v.cfg.Tokens.Get(id)
	if configured == nil || (configured.ExpiresAt != nil && !time.Now().Before(*configured.ExpiresAt)) {
		return strings.Empty, token.ErrInvalidMatch
	}

	var decoded [32]byte
	if err := base64.DecodeRawURL(decoded[:], secret); err != nil {
		return strings.Empty, token.ErrInvalidMatch
	}

	digest := sha256.Sum256(tkn)
	if subtle.ConstantTimeCompare(configured.Hash, digest[:]) != 1 {
		return strings.Empty, token.ErrInvalidMatch
	}
	return configured.Subject, nil
}
