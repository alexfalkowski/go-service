package grpc

import (
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/token"
	grpctoken "github.com/alexfalkowski/go-service/v3/transport/grpc/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// TokenParams defines dependencies for constructing the gRPC token service.
type TokenParams struct {
	signal.In

	// ID generates identifiers for signed tokens.
	ID id.Generator

	// Config provides the gRPC token configuration.
	Config *Config

	// FS resolves signing keys, verification keys, and opaque bearer sources.
	FS *os.FS

	// Name scopes opaque tokens to the service.
	Name env.Name
}

// NewToken selects the configured gRPC token kind. It returns nil when
// authentication is disabled or the configured kind is unknown.
func NewToken(params TokenParams) *grpctoken.Token {
	if !params.Config.IsEnabled() || !params.Config.Token.IsEnabled() {
		return nil
	}
	cfg := params.Config.Token
	kind, ok := token.ParseKind(cfg.Kind)
	if !ok {
		return nil
	}
	return grpctoken.NewToken(cfg, kind, params.FS, params.ID, params.Name)
}

// NewVerifierMap builds verifiers for explicit method policies. It reuses the
// configured token service for its kind, independently of the injected default verifier.
func NewVerifierMap(params TokenParams, t *grpctoken.Token) grpctoken.VerifierMap {
	if !params.Config.IsEnabled() || !params.Config.Token.IsEnabled() {
		return nil
	}

	cfg := params.Config.Token
	verifiers := make(grpctoken.VerifierMap)
	for _, kind := range cfg.Kinds() {
		if t != nil && kind == t.Kind() {
			verifiers[kind] = t
		} else {
			verifiers[kind] = grpctoken.NewToken(cfg, kind, params.FS, params.ID, params.Name)
		}
	}
	return verifiers
}
