package test

import (
	"strconv"
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/config"
	"github.com/alexfalkowski/go-service/v4/flag"
	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/token"
	"github.com/alexfalkowski/go-service/v4/transport/token/jwt"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
	"github.com/alexfalkowski/go-service/v4/transport/token/paseto"
	"github.com/stretchr/testify/require"
)

// NewSignedTokens builds both signed token implementations for shared transport tests.
func NewSignedTokens(cfg *token.Config) map[auth.Kind]SignedToken {
	gen := uuid.NewGenerator()
	return map[auth.Kind]SignedToken{
		auth.JWT:    jwt.NewToken(cfg.JWT, FS, gen),
		auth.Paseto: paseto.NewToken(cfg.Paseto, FS, gen),
	}
}

// SignedToken generates and verifies signed credentials in transport tests.
type SignedToken interface {
	token.Generator
	token.Verifier
}

// NewOpaqueConfig loads the HTTP and gRPC token registries from the shared fixture.
func NewOpaqueConfig(tb testing.TB) *config.Config {
	tb.Helper()

	set := flag.NewFlagSet("test")
	set.AddConfig(FilePath("configs/opaque.config.yaml"))
	cfg, err := config.NewConfig[config.Config](NewDecoder(set), Validator)
	require.NoError(tb, err)
	return cfg
}

// WithWorldOpaqueTokens loads the transport's registry and access policy and sets the client generator.
func WithWorldOpaqueTokens(tb testing.TB, generator token.Generator) WorldOption {
	tb.Helper()

	cfg := NewOpaqueConfig(tb)
	policy := WithWorldAccessPolicy(tb, "opaque-tokens.csv")

	return worldOptionFunc(func(o *options) {
		c := cfg.Transport.HTTP.Token
		if o.grpc {
			c = cfg.Transport.GRPC.Token
		}
		provider, err := opaque.NewProvider(FS, c.Opaque.Registry)
		require.NoError(tb, err)
		o.generator = generator
		o.verifierKind = auth.Opaque
		o.verifier = opaque.NewToken(c.Opaque, FS, provider, Name)
		policy.apply(o)
	})
}

// WithWorldAccessPolicy loads a policy from test/configs/access using the shared RBAC model.
func WithWorldAccessPolicy(tb testing.TB, name string) WorldOption {
	tb.Helper()

	cfg := NewAccessConfig()
	cfg.Policy = FilePath("configs/access/" + name)
	controller, err := access.NewController(cfg, FS)
	require.NoError(tb, err)
	return WithWorldAccessController(controller)
}

// OpaqueToken returns the bearer matching the fixture's all-zero test secret.
func OpaqueToken(id string) string {
	return strings.Concat("test_", id, "_", strings.Repeat("A", 43))
}

// NewGenerator returns a token generator test double that always yields the configured token and error.
func NewGenerator(token string, err error) *Generator {
	return &Generator{token: token, err: err}
}

// Generator is a [token.Generator] test double with fixed output.
type Generator struct {
	err   error
	token string
}

// Generate implements [token.Generator] and returns the configured token and error.
func (g *Generator) Generate(_, _ string) ([]byte, error) {
	return strings.Bytes(g.token), g.err
}

// NewVerifier returns a token verifier test double that accepts exactly one token value.
func NewVerifier(token string) *Verifier {
	return &Verifier{token: token}
}

// Verifier is a [token.Verifier] test double that validates a single expected token.
type Verifier struct {
	token string
}

// Verify implements [token.Verifier] and validates the token matches the configured value.
func (v *Verifier) Verify(token []byte, aud string) (string, error) {
	if bytes.String(token) != v.token {
		return strings.Empty, ErrInvalid
	}

	return UserID.String(), nil
}

// SequenceGenerator is a [token.Generator] test double that returns token-N values.
type SequenceGenerator struct {
	next int
}

// Generate implements [token.Generator] and returns the next token value.
func (g *SequenceGenerator) Generate(_, _ string) ([]byte, error) {
	g.next++

	return []byte("token-" + strconv.Itoa(g.next)), nil
}

// AcceptingVerifier is a [token.Verifier] test double that accepts any token.
type AcceptingVerifier struct{}

// Verify implements [token.Verifier] and returns the shared test user ID.
func (AcceptingVerifier) Verify([]byte, string) (string, error) {
	return UserID.String(), nil
}
