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

// NewToken constructs a generator and verifier for the selected token kind.
//
// Pass [JWT], [Opaque] or [Paseto] to use the corresponding settings in cfg.
// To use the configured default, resolve [Config.Kind] with [ParseKind] first.
// The service name scopes opaque token verification.
//
// NewToken returns nil for a nil config, [Inherit], [None] or an unknown kind.
// For a known kind with missing nested settings, [Token.Generate] and [Token.Verify]
// return [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig].
func NewToken(cfg *Config, kind Kind, fs *os.FS, gen id.Generator, name env.Name) *Token {
	if !cfg.IsEnabled() {
		return nil
	}

	t := &Token{kind: kind}
	switch kind {
	case JWT:
		t.jwt = jwt.NewToken(cfg.JWT, fs, gen)
	case Opaque:
		t.opaque = opaque.NewToken(cfg.Opaque, name)
		t.fs = fs
	case Paseto:
		t.paseto = paseto.NewToken(cfg.Paseto, fs, gen)
	default:
		return nil
	}
	return t
}

// Token supplies and verifies credentials for the configured token kind.
type Token struct {
	fs     *os.FS
	jwt    *jwt.Token
	opaque *opaque.Token
	paseto *paseto.Token
	kind   Kind
}

// Kind reports the implementation selected when the token was constructed.
func (t *Token) Kind() Kind {
	return t.kind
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
// A nil receiver or missing token settings return [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig].
//
// The returned bytes should be treated as read-only. Generate may return a
// zero-allocation byte view over the generated token string. Callers that need
// to mutate the bytes should clone the returned slice first.
func (t *Token) Generate(aud, sub string) ([]byte, error) {
	switch {
	case t == nil:
		return nil, token.ErrInvalidConfig
	case t.jwt != nil:
		tkn, err := t.jwt.Generate(aud, sub)
		return strings.Bytes(tkn), err
	case t.opaque != nil:
		return t.opaque.Bearer(t.fs)
	case t.paseto != nil:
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
// A nil receiver or missing token settings return [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig].
func (t *Token) Verify(tkn []byte, aud string) (string, error) {
	switch {
	case t == nil:
		return strings.Empty, token.ErrInvalidConfig
	case t.jwt != nil:
		sub, err := t.jwt.Verify(bytes.String(tkn), aud)
		return sub, invalidMatch(err)
	case t.opaque != nil:
		sub, err := t.opaque.Verify(bytes.String(tkn))
		return sub, invalidMatch(err)
	case t.paseto != nil:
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
