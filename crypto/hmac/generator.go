package hmac

import (
	"github.com/alexfalkowski/go-service/v4/crypto/rand"
	"github.com/alexfalkowski/go-service/v4/errors"
)

// NewGenerator constructs a Generator that produces HMAC secret material.
//
// The provided generator is used as the cryptographically-secure randomness source.
func NewGenerator(generator *rand.Generator) *Generator {
	return &Generator{generator: generator}
}

// Generator generates secret strings suitable for use as HMAC key material.
type Generator struct {
	generator *rand.Generator
}

// Generate returns a random 64-character alphanumeric HMAC key.
//
// Store the returned string unchanged as the secret referenced by [Config.Key].
// If generation fails, the returned error is prefixed with "hmac".
func (g *Generator) Generate() (string, error) {
	key, err := g.generator.GenerateText(Size)
	return key, g.prefix(err)
}

func (g *Generator) prefix(err error) error {
	return errors.Prefix("hmac", err)
}
