package http

import (
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/id"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport/http/token"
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

// NewVerifierMap builds one verifier for each configured token kind.
// It panics if the configured opaque token hashes cannot be loaded.
// Only endpoints with an explicit authentication policy use these verifiers.
func NewVerifierMap(params TokenParams) token.VerifierMap {
	if !params.Config.IsEnabled() || !params.Config.Token.IsEnabled() {
		return nil
	}

	cfg := params.Config.Token
	verifiers := make(token.VerifierMap)
	for _, kind := range cfg.Kinds() {
		verifiers[kind] = token.NewToken(cfg, kind, params.FS, params.ID, params.Name)
	}
	return verifiers
}

// registerVerifierMap forces [NewVerifierMap] to run before listeners bind.
func registerVerifierMap(_ token.VerifierMap) {}
