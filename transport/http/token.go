package http

import (
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/transport/http/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// TokenParams defines dependencies for constructing the HTTP token service.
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

// NewToken constructs the HTTP token service or returns nil when authentication is disabled.
func NewToken(params TokenParams) *token.Token {
	if !params.Config.IsEnabled() {
		return nil
	}
	return token.NewToken(token.TokenParams{
		Config: params.Config.Token,
		FS:     params.FS,
		ID:     params.ID,
		Name:   params.Name,
	})
}
