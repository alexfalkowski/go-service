package token

import (
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	token "github.com/alexfalkowski/go-service/v3/token/errors"
	"github.com/alexfalkowski/go-service/v3/token/jwt"
	"github.com/alexfalkowski/go-service/v3/token/opaque"
	"github.com/alexfalkowski/go-service/v3/token/paseto"
)

// NewToken constructs a Token facade that can generate and verify tokens for multiple kinds.
//
// The facade delegates to the implementation selected by cfg.Kind:
//
//   - "jwt": token/jwt
//   - "opaque": token/opaque
//   - "paseto": token/paseto
//
// Each implementation uses its nested configuration. The service name scopes
// opaque token verification.
//
// A nil cfg is treated as disabled and returns nil. If Kind selects an implementation whose
// nested config is missing, Generate/Verify return [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig] instead of panicking.
//
// Unknown kinds are treated as invalid configuration by the facade methods: Generate and Verify
// return [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig].
func NewToken(cfg *Config, fs *os.FS, gen id.Generator, name env.Name) *Token {
	if !cfg.IsEnabled() {
		return nil
	}

	return &Token{
		cfg:    cfg,
		fs:     fs,
		jwt:    jwt.NewToken(cfg.JWT, fs, gen),
		opaque: opaque.NewToken(cfg.Opaque, name),
		paseto: paseto.NewToken(cfg.Paseto, fs, gen),
	}
}

// Token supplies and verifies credentials for the configured token kind.
type Token struct {
	cfg    *Config
	fs     *os.FS
	jwt    *jwt.Token
	opaque *opaque.Token
	paseto *paseto.Token
}

// Generate returns a token for the configured kind.
//
// Semantics by kind:
//
//   - "jwt" and "paseto": the token is minted for the provided audience (aud) and
//     subject (sub).
//
//   - "opaque": reads the provisioned bearer on each call, ignoring aud and sub.
//     Use [opaque.Token.Generate] to issue a bearer and registry digest offline.
//
// An absent opaque bearer source or unknown kind returns [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig].
//
// The returned bytes should be treated as read-only. Generate may return a
// zero-allocation byte view over the generated token string. Callers that need
// to mutate the bytes should clone the returned slice first.
func (t *Token) Generate(aud, sub string) ([]byte, error) {
	switch t.cfg.Kind {
	case "jwt":
		if t.jwt == nil {
			return nil, token.ErrInvalidConfig
		}

		tkn, err := t.jwt.Generate(aud, sub)
		return strings.Bytes(tkn), err
	case "opaque":
		if t.cfg.Opaque == nil {
			return nil, token.ErrInvalidConfig
		}

		return t.cfg.Opaque.GetBearer(t.fs)
	case "paseto":
		if t.paseto == nil {
			return nil, token.ErrInvalidConfig
		}

		tkn, err := t.paseto.Generate(aud, sub)
		return strings.Bytes(tkn), err
	default:
		return nil, token.ErrInvalidConfig
	}
}

// Verify validates token for the configured kind and returns the subject identifier.
//
// Semantics by kind:
//
//   - "jwt" and "paseto": verifies the token for the provided audience (aud) and
//     returns the subject ("sub") claim.
//   - "opaque": returns the registered subject for an active service token.
//
// If the configured kind is unknown, Verify returns [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig].
func (t *Token) Verify(tkn []byte, aud string) (string, error) {
	switch t.cfg.Kind {
	case "jwt":
		if t.jwt == nil {
			return strings.Empty, token.ErrInvalidConfig
		}

		sub, err := t.jwt.Verify(bytes.String(tkn), aud)
		return sub, invalidMatch(err)
	case "opaque":
		if t.opaque == nil {
			return strings.Empty, token.ErrInvalidConfig
		}

		sub, err := t.opaque.Verify(bytes.String(tkn))
		return sub, invalidMatch(err)
	case "paseto":
		if t.paseto == nil {
			return strings.Empty, token.ErrInvalidConfig
		}

		sub, err := t.paseto.Verify(bytes.String(tkn), aud)
		return sub, invalidMatch(err)
	default:
		return strings.Empty, token.ErrInvalidConfig
	}
}

func invalidMatch(err error) error {
	if err == nil {
		return nil
	}

	if isTokenSentinel(err) {
		return err
	}

	if isInvalidMatch(err) {
		return errors.Join(token.ErrInvalidMatch, err)
	}

	if isPasetoRuleError(err) || errors.Is(err, jwt.ErrTokenUnverifiable) {
		return err
	}

	return errors.Join(token.ErrInvalidMatch, err)
}

func isTokenSentinel(err error) bool {
	return errors.Is(err, token.ErrInvalidMatch) ||
		errors.Is(err, token.ErrInvalidConfig) ||
		errors.Is(err, token.ErrInvalidIssuer) ||
		errors.Is(err, token.ErrInvalidAudience) ||
		errors.Is(err, token.ErrInvalidSubject) ||
		errors.Is(err, token.ErrInvalidAlgorithm) ||
		errors.Is(err, token.ErrInvalidKeyID) ||
		errors.Is(err, token.ErrInvalidTime)
}

func isInvalidMatch(err error) bool {
	return errors.Is(err, jwt.ErrTokenMalformed) ||
		errors.Is(err, jwt.ErrTokenSignatureInvalid) ||
		errors.Is(err, paseto.TokenError{})
}

func isPasetoRuleError(err error) bool {
	return errors.Is(err, paseto.RuleError{})
}
