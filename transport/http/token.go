package http

import (
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/token"
	httptoken "github.com/alexfalkowski/go-service/v3/transport/http/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// TokenParams defines dependencies for constructing the HTTP token services.
type TokenParams struct {
	signal.In

	// ID generates identifiers for signed tokens.
	ID id.Generator

	// Config provides the HTTP token configuration.
	Config *Config

	// FS resolves signing keys, verification keys, and opaque bearer sources.
	FS *os.FS

	// Name scopes opaque tokens to the service.
	Name env.Name
}

// NewTokenMap builds the token services shared by the transport default and explicit routes.
func NewTokenMap(params TokenParams) httptoken.TokenMap {
	if !params.Config.IsEnabled() || !params.Config.Token.IsEnabled() {
		return nil
	}

	cfg := params.Config.Token
	tokens := make(httptoken.TokenMap)
	if cfg.JWT != nil {
		tokens["jwt"] = httptoken.NewToken(&token.Config{Kind: "jwt", JWT: cfg.JWT}, params.FS, params.ID, params.Name)
	}
	if cfg.Opaque != nil {
		tokens["opaque"] = httptoken.NewToken(&token.Config{Kind: "opaque", Opaque: cfg.Opaque}, params.FS, params.ID, params.Name)
	}
	if cfg.Paseto != nil {
		tokens["paseto"] = httptoken.NewToken(&token.Config{Kind: "paseto", Paseto: cfg.Paseto}, params.FS, params.ID, params.Name)
	}
	return tokens
}

// NewToken selects the default HTTP token service or returns nil when authentication is disabled.
func NewToken(cfg *Config, tokens httptoken.TokenMap) *httptoken.Token {
	if !cfg.IsEnabled() || !cfg.Token.IsEnabled() {
		return nil
	}
	return tokens[cfg.Token.Kind]
}

// NewVerifierMap registers the transport default independently of the verifiers for explicit token kinds.
func NewVerifierMap(tokens httptoken.TokenMap, verifier httptoken.Verifier) httptoken.VerifierMap {
	if tokens == nil && verifier == nil {
		return nil
	}

	verifiers := make(httptoken.VerifierMap)
	if verifier != nil {
		verifiers[http.AuthDefault] = verifier
	}
	if t := tokens["jwt"]; t != nil {
		verifiers[http.AuthJWT] = t
	}
	if t := tokens["opaque"]; t != nil {
		verifiers[http.AuthOpaque] = t
	}
	if t := tokens["paseto"]; t != nil {
		verifiers[http.AuthPaseto] = t
	}
	return verifiers
}
