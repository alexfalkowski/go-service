package http

import (
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/id"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/http/token"
	"github.com/alexfalkowski/go-service/v4/transport/token/jwt"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
	"github.com/alexfalkowski/go-service/v4/transport/token/paseto"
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
// It returns a nil map when tokens are disabled. An unreadable or invalid
// opaque registry fails startup before either transport binds a listener.
func NewVerifierMap(params TokenParams) (token.VerifierMap, error) {
	if !params.Config.IsEnabled() || !params.Config.Token.IsEnabled() {
		return nil, nil
	}

	cfg := params.Config.Token
	verifiers := make(token.VerifierMap)
	if cfg.JWT.IsEnabled() {
		verifiers[auth.JWT] = jwt.NewToken(cfg.JWT, params.FS, params.ID)
	}
	if cfg.Opaque.IsEnabled() {
		provider, err := opaque.NewProvider(params.FS, cfg.Opaque.Registry)
		if err != nil {
			return nil, err
		}
		verifiers[auth.Opaque] = opaque.NewToken(cfg.Opaque, params.FS, provider, params.Name)
	}
	if cfg.Paseto.IsEnabled() {
		verifiers[auth.Paseto] = paseto.NewToken(cfg.Paseto, params.FS, params.ID)
	}
	return verifiers, nil
}

// registerVerifierMap forces [NewVerifierMap] to run before listeners bind.
func registerVerifierMap(_ token.VerifierMap) {}
