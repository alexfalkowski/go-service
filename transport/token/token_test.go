package token_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/token"
	"github.com/alexfalkowski/go-service/v4/transport/token/errors"
	"github.com/alexfalkowski/go-service/v4/transport/token/jwt"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
	"github.com/alexfalkowski/go-service/v4/transport/token/paseto"
	"github.com/stretchr/testify/require"
)

func TestVerifyReturnsSubjectForMatchingAudience(t *testing.T) {
	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			cfg := test.NewToken()
			tkn := test.NewSignedTokens(cfg)[kind]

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

func TestConfigValidatesConfiguredKinds(t *testing.T) {
	cfg := test.NewToken()
	require.NoError(t, test.Validator.Struct(cfg))
	require.NoError(t, test.Validator.Struct(&token.Config{JWT: cfg.JWT}))
	require.NoError(t, test.Validator.Struct(&token.Config{Paseto: cfg.Paseto}))
	require.NoError(t, test.Validator.Struct(test.NewOpaqueClientToken("env:REPORTS_TOKEN")))
	require.Error(t, test.Validator.Struct(&token.Config{}))
	require.Error(t, test.Validator.Struct(&token.Config{Opaque: &opaque.Config{}}))
}

func TestDisabledTokensRejectGenerationAndVerification(t *testing.T) {
	for name, tkn := range map[string]interface {
		token.Generator
		token.Verifier
	}{
		"jwt":    jwt.NewToken(nil, test.FS, nil),
		"opaque": opaque.NewToken(nil, test.FS, nil, test.Name),
		"paseto": paseto.NewToken(nil, test.FS, nil),
	} {
		t.Run(name, func(t *testing.T) {
			gen, err := tkn.Generate("hello", test.UserID.String())
			require.Nil(t, gen)
			require.ErrorIs(t, err, errors.ErrInvalidConfig)

			sub, err := tkn.Verify([]byte("test"), "hello")
			require.Equal(t, strings.Empty, sub)
			require.ErrorIs(t, err, errors.ErrInvalidConfig)
		})
	}
}

func TestMalformedSignedTokensReturnInvalidMatch(t *testing.T) {
	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			cfg := test.NewToken()
			tkn := test.NewSignedTokens(cfg)[kind]

			sub, err := tkn.Verify([]byte("test"), "hello")
			require.Equal(t, strings.Empty, sub)
			require.ErrorIs(t, err, errors.ErrInvalidMatch)
		})
	}
}
