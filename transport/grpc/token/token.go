package token

import (
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/token"
)

// NewToken wraps [token.NewToken] for gRPC using the selected concrete kind.
func NewToken(cfg *token.Config, kind token.Kind, fs *os.FS, gen id.Generator, name env.Name) *Token {
	t := token.NewToken(cfg, kind, fs, gen, name)
	if t == nil {
		return nil
	}
	return &Token{Token: t}
}

// Token wraps *[github.com/alexfalkowski/go-service/v3/token.Token] for gRPC transport integration.
//
// It exists so transport-level wiring can keep a distinct type for gRPC token functionality while still
// delegating generation and verification to the underlying token implementation.
type Token struct {
	*token.Token
}
