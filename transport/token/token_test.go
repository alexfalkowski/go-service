package token_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/token"
	"github.com/alexfalkowski/go-service/v4/transport/token/errors"
	"github.com/alexfalkowski/go-service/v4/transport/token/jwt"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
	"github.com/alexfalkowski/go-service/v4/transport/token/paseto"
	"github.com/stretchr/testify/require"
)

func TestConfiguredTokenKinds(t *testing.T) {
	var disabled *token.Config
	require.Empty(t, disabled.Kinds())

	cfg := test.NewToken()
	require.ElementsMatch(t, []auth.Kind{auth.JWT, auth.Paseto}, cfg.Kinds())

	cfg.Opaque = test.NewOpaqueClientToken("env:REPORTS_TOKEN").Opaque
	require.ElementsMatch(t, []auth.Kind{auth.JWT, auth.Opaque, auth.Paseto}, cfg.Kinds())
}

func TestNewTokenSelectsExplicitKind(t *testing.T) {
	cfg := test.NewToken()
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, auth.JWT, test.FS, gen, test.Name)
	require.NotNil(t, tkn)
	require.Equal(t, auth.JWT, tkn.Kind())

	raw, err := tkn.Generate("hello", test.UserID.String())
	require.NoError(t, err)
	sub, err := jwt.NewToken(cfg.JWT, test.FS, gen).Verify(bytes.String(raw), "hello")
	require.NoError(t, err)
	require.Equal(t, test.UserID.String(), sub)
}

func TestGenerateCreatesSupportedTokenKinds(t *testing.T) {
	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			cfg := test.NewToken()
			gen := uuid.NewGenerator()
			tkn := token.NewToken(cfg, kind, test.FS, gen, test.Name)

			_, err := tkn.Generate("hello", test.UserID.String())
			require.NoError(t, err)
		})
	}
}

func TestVerifyReturnsSubjectForMatchingAudience(t *testing.T) {
	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			cfg := test.NewToken()
			gen := uuid.NewGenerator()
			tkn := token.NewToken(cfg, kind, test.FS, gen, test.Name)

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
	cfg := test.NewToken()
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, auth.JWT, test.FS, gen, test.Name)

	raw, err := tkn.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	jwtToken := jwt.NewToken(cfg.JWT, test.FS, gen)
	sub, err := jwtToken.Verify(bytes.String(raw), "hello")
	require.NoError(t, err)
	require.Equal(t, test.UserID.String(), sub)
}

func TestVerifyDispatchesOpaqueToConcreteImplementation(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{}, test.FS, test.Name)
	bearer, digest, err := issuer.Generate("reports", test.Rand)
	require.NoError(t, err)

	t.Setenv("REPORTS_TOKEN_HASH", digest)
	cfg := &opaque.Config{Tokens: opaque.Tokens{{ID: "reports", Subject: "reporting", Hash: "env:REPORTS_TOKEN_HASH"}}}
	require.NoError(t, test.Validator.Struct(cfg))
	tkn := token.NewToken(&token.Config{Opaque: cfg}, auth.Opaque, test.FS, nil, test.Name)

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
	tkn := token.NewToken(cfg, auth.Opaque, test.FS, nil, "client")

	issued, err := tkn.Generate("GET /reports", "user")
	require.Error(t, err)
	require.Empty(t, issued)

	bearer := test.OpaqueToken("reports")
	require.NoError(t, test.FS.WriteFile(path, []byte(bearer), 0o600))
	for _, audience := range []string{"GET /reports", "/greet.v1.GreeterService/SayHello"} {
		issued, err := tkn.Generate(audience, "user")
		require.NoError(t, err)
		require.Equal(t, bearer, bytes.String(issued))
	}

	rotated := test.OpaqueToken("other")
	require.NoError(t, test.FS.WriteFile(path, []byte(rotated), 0o600))
	issued, err = tkn.Generate("GET /reports", "user")
	require.NoError(t, err)
	require.Equal(t, rotated, bytes.String(issued))
}

func TestGenerateRejectsUnavailableOpaqueBearer(t *testing.T) {
	cfg := test.NewOpaqueClientToken("env:REPORTS_TOKEN")
	tkn := token.NewToken(cfg, auth.Opaque, test.FS, nil, "client")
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
	cfg := test.NewToken()
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, auth.Paseto, test.FS, gen, test.Name)

	raw, err := tkn.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	pasetoToken := paseto.NewToken(cfg.Paseto, test.FS, gen)
	sub, err := pasetoToken.Verify(bytes.String(raw), "hello")
	require.NoError(t, err)
	require.Equal(t, test.UserID.String(), sub)
}

func TestVerifyRejectsPasetoEmptySubject(t *testing.T) {
	cfg := test.NewToken()
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, auth.Paseto, test.FS, gen, test.Name)

	raw, err := tkn.Generate("hello", strings.Empty)
	require.NoError(t, err)

	sub, err := tkn.Verify(raw, "hello")
	require.Equal(t, strings.Empty, sub)
	require.ErrorIs(t, err, errors.ErrInvalidSubject)
}

func TestVerifyRejectsJWTEmptySubject(t *testing.T) {
	cfg := test.NewToken()
	gen := uuid.NewGenerator()
	tkn := token.NewToken(cfg, auth.JWT, test.FS, gen, test.Name)

	raw, err := tkn.Generate("hello", strings.Empty)
	require.NoError(t, err)

	sub, err := tkn.Verify(raw, "hello")
	require.Equal(t, strings.Empty, sub)
	require.ErrorIs(t, err, errors.ErrInvalidSubject)
}

func TestConfigValidatesConfiguredKinds(t *testing.T) {
	cfg := test.NewToken()
	require.NoError(t, test.Validator.Struct(cfg))
	require.NoError(t, test.Validator.Struct(&token.Config{JWT: cfg.JWT}))
	require.NoError(t, test.Validator.Struct(&token.Config{Paseto: cfg.Paseto}))
	require.NoError(t, test.Validator.Struct(test.NewOpaqueClientToken("env:REPORTS_TOKEN")))
	require.Error(t, test.Validator.Struct(&token.Config{}))
	require.Error(t, test.Validator.Struct(&token.Config{Opaque: &opaque.Config{}}))
}

func TestNewTokenRejectsUnsupportedKinds(t *testing.T) {
	cfg := test.NewToken()
	for _, kind := range []auth.Kind{auth.None, 255} {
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
	require.Nil(t, token.NewToken(nil, auth.JWT, nil, nil, test.Name))
}

func TestRejectsInvalidKindConfig(t *testing.T) {
	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "opaque": auth.Opaque, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			cfg := &token.Config{}
			tkn := token.NewToken(cfg, kind, test.FS, nil, test.Name)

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
	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			cfg := test.NewToken()
			tkn := token.NewToken(cfg, kind, test.FS, nil, test.Name)

			gen, err := tkn.Generate("hello", test.UserID.String())
			require.Nil(t, gen)
			require.ErrorIs(t, err, errors.ErrInvalidConfig)
		})
	}
}

func TestRejectsInvalidMatchClassification(t *testing.T) {
	gen := uuid.NewGenerator()

	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			cfg := test.NewToken()
			tkn := token.NewToken(cfg, kind, test.FS, gen, test.Name)

			sub, err := tkn.Verify([]byte("test"), "hello")
			require.Equal(t, strings.Empty, sub)
			require.ErrorIs(t, err, errors.ErrInvalidMatch)
		})
	}
}

func TestVerifyPreservesJWTKeyError(t *testing.T) {
	cfg := test.NewToken()
	cfg.JWT.Keys.Get(cfg.JWT.Key).Public = ""
	tkn := token.NewToken(cfg, auth.JWT, test.FS, uuid.NewGenerator(), test.Name)

	raw, err := tkn.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	sub, err := tkn.Verify(raw, "hello")
	require.Empty(t, sub)
	require.ErrorIs(t, err, jwt.ErrTokenUnverifiable)
	require.NotErrorIs(t, err, errors.ErrInvalidMatch)
}

func TestVerifyRedactsPasetoTokenError(t *testing.T) {
	cfg := test.NewToken()
	tkn := token.NewToken(cfg, auth.Paseto, test.FS, uuid.NewGenerator(), test.Name)

	sub, err := tkn.Verify([]byte("secret-header.secret-claims.signature"), "hello")

	require.Equal(t, strings.Empty, sub)
	require.ErrorIs(t, err, errors.ErrInvalidMatch)
	require.NotContains(t, err.Error(), "secret-header")
	require.NotContains(t, err.Error(), "secret-claims")
}
