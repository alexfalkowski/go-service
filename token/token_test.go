package token_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/id/uuid"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/alexfalkowski/go-service/v3/token/errors"
	"github.com/alexfalkowski/go-service/v3/token/jwt"
	"github.com/alexfalkowski/go-service/v3/token/opaque"
	"github.com/alexfalkowski/go-service/v3/token/paseto"
	"github.com/stretchr/testify/require"
)

func TestConfiguredTokenKinds(t *testing.T) {
	var disabled *token.Config
	require.Empty(t, disabled.Kinds())

	cfg := test.NewToken("paseto")
	require.ElementsMatch(t, []token.Kind{token.JWT, token.Paseto}, cfg.Kinds())

	cfg.Opaque = test.NewOpaqueClientToken("env:REPORTS_TOKEN").Opaque
	require.ElementsMatch(t, []token.Kind{token.JWT, token.Opaque, token.Paseto}, cfg.Kinds())
}

func TestNewTokenExplicitKindPreservesDefault(t *testing.T) {
	cfg := test.NewToken("paseto")
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, token.JWT, test.FS, gen, test.Name)
	require.NotNil(t, tkn)
	require.Equal(t, token.JWT, tkn.Kind())

	raw, err := tkn.Generate("hello", test.UserID.String())
	require.NoError(t, err)
	sub, err := jwt.NewToken(cfg.JWT, test.FS, gen).Verify(bytes.String(raw), "hello")
	require.NoError(t, err)
	require.Equal(t, test.UserID.String(), sub)
	require.Equal(t, "paseto", cfg.Kind)
}

func TestGenerateCreatesSupportedTokenKinds(t *testing.T) {
	for _, kind := range []string{"jwt", "paseto"} {
		t.Run(kind, func(t *testing.T) {
			cfg := test.NewToken(kind)
			gen := uuid.NewGenerator()
			tkn := token.NewToken(cfg, test.RequireTokenKind(t, cfg), test.FS, gen, test.Name)

			_, err := tkn.Generate("hello", test.UserID.String())
			require.NoError(t, err)
		})
	}
}

func TestVerifyReturnsSubjectForMatchingAudience(t *testing.T) {
	for _, kind := range []string{"jwt", "paseto"} {
		t.Run(kind, func(t *testing.T) {
			cfg := test.NewToken(kind)
			gen := uuid.NewGenerator()
			tkn := token.NewToken(cfg, test.RequireTokenKind(t, cfg), test.FS, gen, test.Name)

			token, err := tkn.Generate("hello", test.UserID.String())
			require.NoError(t, err)

			sub, err := tkn.Verify(token, "hello")
			require.NoError(t, err)
			require.Equal(t, test.UserID.String(), sub)

			sub, err = tkn.Verify(token, "other")
			require.Equal(t, strings.Empty, sub)
			require.Error(t, err)
			require.NotErrorIs(t, err, errors.ErrInvalidMatch)
		})
	}
}

func TestVerifyDispatchesJWTToConcreteImplementation(t *testing.T) {
	cfg := test.NewToken("jwt")
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, token.JWT, test.FS, gen, test.Name)

	raw, err := tkn.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	jwtToken := jwt.NewToken(cfg.JWT, test.FS, gen)
	sub, err := jwtToken.Verify(bytes.String(raw), "hello")
	require.NoError(t, err)
	require.Equal(t, test.UserID.String(), sub)
}

func TestVerifyDispatchesOpaqueToConcreteImplementation(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{}, test.Name)
	bearer, digest, err := issuer.Generate("reports", test.Rand)
	require.NoError(t, err)

	cfg := &opaque.Config{Tokens: opaque.Tokens{{ID: "reports", Subject: "reporting", Hash: digest}}}
	require.NoError(t, test.Validator.Struct(cfg))
	tkn := token.NewToken(&token.Config{Kind: "opaque", Opaque: cfg}, token.Opaque, test.FS, nil, test.Name)

	sub, err := tkn.Verify([]byte(bearer), "GET /reports")
	require.NoError(t, err)
	require.Equal(t, "reporting", sub)

	issued, err := tkn.Generate("GET /reports", sub)
	require.ErrorIs(t, err, errors.ErrInvalidConfig)
	require.Empty(t, issued)
}

func TestGenerateReadsProvisionedOpaqueBearer(t *testing.T) {
	path := test.FS.Join(t.TempDir(), "bearer")
	cfg := test.NewOpaqueClientToken("file:" + path)
	tkn := token.NewToken(cfg, token.Opaque, test.FS, nil, "client")

	issued, err := tkn.Generate("GET /reports", "user")
	require.Error(t, err)
	require.Empty(t, issued)

	bearer := test.OpaqueToken("reports")
	require.NoError(t, test.FS.WriteFile(path, []byte(bearer), 0o600))
	for _, audience := range []string{"GET /reports", "/greet.v1.GreeterService/SayHello"} {
		issued, err := tkn.Generate(audience, "user")
		require.NoError(t, err)
		require.Equal(t, bearer, string(issued))
	}

	rotated := test.OpaqueToken("other")
	require.NoError(t, test.FS.WriteFile(path, []byte(rotated), 0o600))
	issued, err = tkn.Generate("GET /reports", "user")
	require.NoError(t, err)
	require.Equal(t, rotated, string(issued))
}

func TestGenerateRejectsUnavailableOpaqueBearer(t *testing.T) {
	cfg := test.NewOpaqueClientToken("env:REPORTS_TOKEN")
	tkn := token.NewToken(cfg, token.Opaque, test.FS, nil, "client")
	t.Setenv("REPORTS_TOKEN", "")
	require.NoError(t, os.Unsetenv("REPORTS_TOKEN"))
	issued, err := tkn.Generate("GET /reports", "user")
	require.ErrorIs(t, err, os.ErrEnvSourceMissing)
	require.Empty(t, issued)

	for _, tt := range []struct{ name, value string }{
		{"empty", ""},
		{"scheme included", "Bearer credential-material"},
		{"invalid metadata", "credential-material\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("REPORTS_TOKEN", tt.value)
			issued, err := tkn.Generate("GET /reports", "user")
			require.ErrorIs(t, err, errors.ErrInvalidConfig)
			require.NotContains(t, err.Error(), "credential-material")
			require.Empty(t, issued)
		})
	}
}

func TestVerifyDispatchesPasetoToConcreteImplementation(t *testing.T) {
	cfg := test.NewToken("paseto")
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, token.Paseto, test.FS, gen, test.Name)

	raw, err := tkn.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	pasetoToken := paseto.NewToken(cfg.Paseto, test.FS, gen)
	sub, err := pasetoToken.Verify(bytes.String(raw), "hello")
	require.NoError(t, err)
	require.Equal(t, test.UserID.String(), sub)
}

func TestVerifyRejectsPasetoEmptySubject(t *testing.T) {
	cfg := test.NewToken("paseto")
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, token.Paseto, test.FS, gen, test.Name)

	raw, err := tkn.Generate("hello", strings.Empty)
	require.NoError(t, err)

	sub, err := tkn.Verify(raw, "hello")
	require.Equal(t, strings.Empty, sub)
	require.ErrorIs(t, err, errors.ErrInvalidSubject)
}

func TestVerifyRejectsJWTEmptySubject(t *testing.T) {
	cfg := test.NewToken("jwt")
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, token.JWT, test.FS, gen, test.Name)

	raw, err := tkn.Generate("hello", strings.Empty)
	require.NoError(t, err)

	sub, err := tkn.Verify(raw, "hello")
	require.Equal(t, strings.Empty, sub)
	require.ErrorIs(t, err, errors.ErrInvalidSubject)
}

func TestConfigRejectsInvalidValues(t *testing.T) {
	valid := test.NewToken("jwt")
	tests := []struct {
		config *token.Config
		name   string
	}{
		{
			name:   "missing kind",
			config: &token.Config{JWT: valid.JWT},
		},
		{
			name:   "unknown kind",
			config: &token.Config{Kind: "none"},
		},
		{
			name:   "missing jwt config",
			config: &token.Config{Kind: "jwt"},
		},
		{
			name:   "missing opaque config",
			config: &token.Config{Kind: "opaque"},
		},
		{
			name:   "missing opaque tokens",
			config: &token.Config{Kind: "opaque", Opaque: &opaque.Config{}},
		},
		{
			name:   "missing paseto config",
			config: &token.Config{Kind: "paseto"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Error(t, test.Validator.Struct(tt.config))
		})
	}

	for _, kind := range []string{"jwt", "paseto"} {
		t.Run(kind, func(t *testing.T) {
			require.NoError(t, test.Validator.Struct(test.NewToken(kind)))
		})
	}
}

func TestNewTokenRejectsUnknownKindConfiguration(t *testing.T) {
	for _, name := range []string{strings.Empty, "default", "inherit", "none", "unknown"} {
		_, ok := token.ParseKind(name)
		require.False(t, ok, "unsupported configuration name %q", name)
	}

	cfg := test.NewToken("jwt")
	for _, kind := range []token.Kind{token.Inherit, token.None, 255} {
		tkn := token.NewToken(cfg, kind, test.FS, nil, test.Name)
		require.Nil(t, tkn, "unsupported token kind %d", kind)

		gen, err := tkn.Generate("hello", test.UserID.String())
		require.Nil(t, gen)
		require.ErrorIs(t, err, errors.ErrInvalidConfig)

		sub, err := tkn.Verify([]byte("test"), "hello")
		require.Equal(t, strings.Empty, sub)
		require.ErrorIs(t, err, errors.ErrInvalidConfig)
	}
}

func TestNewTokenReturnsNilForNilConfig(t *testing.T) {
	require.Nil(t, token.NewToken(nil, token.JWT, nil, nil, test.Name))
}

func TestRejectsInvalidKindConfig(t *testing.T) {
	for _, kind := range []string{"jwt", "opaque", "paseto"} {
		t.Run(kind, func(t *testing.T) {
			cfg := &token.Config{Kind: kind}
			tkn := token.NewToken(cfg, test.RequireTokenKind(t, cfg), test.FS, nil, test.Name)

			gen, err := tkn.Generate("hello", test.UserID.String())
			require.Nil(t, gen)
			require.ErrorIs(t, err, errors.ErrInvalidConfig)

			sub, err := tkn.Verify([]byte("test"), "hello")
			require.Equal(t, strings.Empty, sub)
			require.ErrorIs(t, err, errors.ErrInvalidConfig)
		})
	}
}

func TestInvalidDependenciesDoNotPanic(t *testing.T) {
	for _, kind := range []string{"jwt", "paseto"} {
		t.Run(kind, func(t *testing.T) {
			cfg := test.NewToken(kind)
			tkn := token.NewToken(cfg, test.RequireTokenKind(t, cfg), test.FS, nil, test.Name)

			gen, err := tkn.Generate("hello", test.UserID.String())
			require.Nil(t, gen)
			require.ErrorIs(t, err, errors.ErrInvalidConfig)
		})
	}
}

func TestRejectsInvalidMatchClassification(t *testing.T) {
	gen := uuid.NewGenerator()

	for _, kind := range []string{"jwt", "paseto"} {
		t.Run(kind, func(t *testing.T) {
			cfg := test.NewToken(kind)
			tkn := token.NewToken(cfg, test.RequireTokenKind(t, cfg), test.FS, gen, test.Name)

			sub, err := tkn.Verify([]byte("test"), "hello")
			require.Equal(t, strings.Empty, sub)
			require.ErrorIs(t, err, errors.ErrInvalidMatch)
		})
	}
}

func TestVerifyPreservesJWTKeyError(t *testing.T) {
	cfg := test.NewToken("jwt")
	cfg.JWT.Keys.Get(cfg.JWT.Key).Public = ""
	tkn := token.NewToken(cfg, token.JWT, test.FS, uuid.NewGenerator(), test.Name)

	raw, err := tkn.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	sub, err := tkn.Verify(raw, "hello")
	require.Empty(t, sub)
	require.ErrorIs(t, err, jwt.ErrTokenUnverifiable)
	require.NotErrorIs(t, err, errors.ErrInvalidMatch)
}

func TestVerifyRedactsPasetoTokenError(t *testing.T) {
	cfg := test.NewToken("paseto")
	tkn := token.NewToken(cfg, token.Paseto, test.FS, uuid.NewGenerator(), test.Name)

	sub, err := tkn.Verify([]byte("secret-header.secret-claims.signature"), "hello")

	require.Equal(t, strings.Empty, sub)
	require.ErrorIs(t, err, errors.ErrInvalidMatch)
	require.NotContains(t, err.Error(), "secret-header")
	require.NotContains(t, err.Error(), "secret-claims")
}
