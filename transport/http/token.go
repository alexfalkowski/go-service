package http

import (
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/id"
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
	for _, kind := range cfg.Kinds() {
		tokens[kind] = httptoken.NewToken(cfg, kind, params.FS, params.ID, params.Name)
	}
	return tokens
}

// NewToken selects the configured HTTP token service. It returns nil when
// authentication is disabled or the configured kind is unknown.
func NewToken(cfg *Config, tokens httptoken.TokenMap) *httptoken.Token {
	if !cfg.IsEnabled() || !cfg.Token.IsEnabled() {
		return nil
	}
	kind, ok := token.ParseKind(cfg.Token.Kind)
	if !ok {
		return nil
	}
	return tokens[kind]
}

// NewVerifierMap registers the transport default independently of the verifiers for explicit token kinds.
func NewVerifierMap(tokens httptoken.TokenMap, verifier httptoken.Verifier) httptoken.VerifierMap {
	if tokens == nil && verifier == nil {
		return nil
	}

	verifiers := make(httptoken.VerifierMap)
	if verifier != nil {
		verifiers[token.Inherit] = verifier
	}
	for kind, t := range tokens {
		if kind.IsTokenRequired() && t != nil {
			verifiers[kind] = t
		}
	}
	return verifiers
}
