package jwt_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/crypto/ed25519"
	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/token/errors"
	"github.com/alexfalkowski/go-service/v4/transport/token/jwt"
	"github.com/alexfalkowski/go-service/v4/transport/token/keys"
	"github.com/stretchr/testify/require"
)

func TestConfigRejectsInvalidValues(t *testing.T) {
	valid := test.NewToken().JWT
	tests := []struct {
		config *jwt.Config
		name   string
	}{
		{
			name: "missing issuer",
			config: &jwt.Config{
				Key:        valid.Key,
				Keys:       valid.Keys,
				Expiration: time.Hour,
			},
		},
		{
			name: "missing key",
			config: &jwt.Config{
				Issuer:     "iss",
				Keys:       valid.Keys,
				Expiration: time.Hour,
			},
		},
		{
			name: "missing keys",
			config: &jwt.Config{
				Issuer:     "iss",
				Key:        valid.Key,
				Expiration: time.Hour,
			},
		},
		{
			name: "invalid leeway precision",
			config: &jwt.Config{
				Issuer:     "iss",
				Key:        valid.Key,
				Keys:       valid.Keys,
				Expiration: time.Hour,
				Leeway:     time.Millisecond,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Error(t, test.Validator.Struct(tt.config))
		})
	}

	require.NoError(t, test.Validator.Struct(valid))
}

func TestTokenGeneratesAndVerifiesValidToken(t *testing.T) {
	cfg := test.NewToken()
	token := jwt.NewToken(cfg.JWT, test.FS, uuid.NewGenerator())

	tkn, err := token.Generate("hello", test.UserID.String())
	require.NoError(t, err)
	require.NotEmpty(t, tkn)

	sub, err := token.Verify(tkn, "hello")
	require.NoError(t, err)
	require.Equal(t, test.UserID.String(), sub)

	t.Run("multiple audiences", func(t *testing.T) {
		tkn := signedJWT(t, cfg.JWT, nil, func(claims *jwt.RegisteredClaims) {
			claims.Audience = []string{"other", "hello"}
		})

		sub, err := token.Verify(tkn, "hello")
		require.NoError(t, err)
		require.Equal(t, test.UserID.String(), sub)
	})
}

func TestVerifyWithLeeway(t *testing.T) {
	cfg := test.NewToken()
	cfg.JWT.Leeway = time.Minute
	token := jwt.NewToken(cfg.JWT, test.FS, uuid.NewGenerator())
	now := time.Now()

	t.Run("issuer clock ahead within leeway", func(t *testing.T) {
		tkn := signedJWT(t, cfg.JWT, nil, func(claims *jwt.RegisteredClaims) {
			issuedAt := now.Add((30 * time.Second).Duration())
			claims.IssuedAt = &jwt.NumericDate{Time: issuedAt}
			claims.NotBefore = &jwt.NumericDate{Time: issuedAt}
			claims.ExpiresAt = &jwt.NumericDate{Time: issuedAt.Add(cfg.JWT.Expiration.Duration())}
		})

		sub, err := token.Verify(tkn, "hello")
		require.NoError(t, err)
		require.Equal(t, test.UserID.String(), sub)
	})

	t.Run("issuer clock ahead beyond leeway", func(t *testing.T) {
		tkn := signedJWT(t, cfg.JWT, nil, func(claims *jwt.RegisteredClaims) {
			issuedAt := now.Add((2 * time.Minute).Duration())
			claims.IssuedAt = &jwt.NumericDate{Time: issuedAt}
			claims.NotBefore = &jwt.NumericDate{Time: issuedAt}
			claims.ExpiresAt = &jwt.NumericDate{Time: issuedAt.Add(cfg.JWT.Expiration.Duration())}
		})

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidTime)
	})

	t.Run("expired within leeway", func(t *testing.T) {
		tkn := signedJWT(t, cfg.JWT, nil, func(claims *jwt.RegisteredClaims) {
			expiresAt := now.Add(-(30 * time.Second).Duration())
			issuedAt := expiresAt.Add(-cfg.JWT.Expiration.Duration())
			claims.IssuedAt = &jwt.NumericDate{Time: issuedAt}
			claims.NotBefore = &jwt.NumericDate{Time: issuedAt}
			claims.ExpiresAt = &jwt.NumericDate{Time: expiresAt}
		})

		sub, err := token.Verify(tkn, "hello")
		require.NoError(t, err)
		require.Equal(t, test.UserID.String(), sub)
	})

	t.Run("expired beyond leeway", func(t *testing.T) {
		tkn := signedJWT(t, cfg.JWT, nil, func(claims *jwt.RegisteredClaims) {
			expiresAt := now.Add(-(2 * time.Minute).Duration())
			issuedAt := expiresAt.Add(-cfg.JWT.Expiration.Duration())
			claims.IssuedAt = &jwt.NumericDate{Time: issuedAt}
			claims.NotBefore = &jwt.NumericDate{Time: issuedAt}
			claims.ExpiresAt = &jwt.NumericDate{Time: expiresAt}
		})

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidTime)
	})
}

func TestTokenRejectsInvalidToken(t *testing.T) {
	cfg := test.NewToken()
	gen := uuid.NewGenerator()
	token := jwt.NewToken(cfg.JWT, test.FS, gen)

	tests := []struct {
		name    string
		value   string
		wantErr error
	}{
		{
			name:    "malformed token",
			value:   "invalid",
			wantErr: jwt.ErrTokenMalformed,
		},
		{
			name:    "unexpected signing method",
			value:   "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
			wantErr: errors.ErrInvalidAlgorithm,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub, err := token.Verify(strings.Bytes(tt.value), "hello")
			require.Empty(t, sub)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}

	t.Run("missing audience", func(t *testing.T) {
		tkn := signedJWT(t, cfg.JWT, nil, func(claims *jwt.RegisteredClaims) {
			claims.Audience = nil
		})

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidAudience)
	})

	t.Run("empty audience", func(t *testing.T) {
		tkn, err := token.Generate("", test.UserID.String())
		require.NoError(t, err)

		sub, err := token.Verify(tkn, "")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidAudience)
	})

	t.Run("invalid audience", func(t *testing.T) {
		tkn, err := token.Generate("hello", test.UserID.String())
		require.NoError(t, err)
		require.NotEmpty(t, tkn)

		sub, err := token.Verify(tkn, "test")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidAudience)
	})

	t.Run("invalid issuer", func(t *testing.T) {
		issuerCfg := cloneConfig(cfg.JWT)
		issuerCfg.Issuer = "test"
		issuerToken := jwt.NewToken(issuerCfg, test.FS, gen)

		tkn, err := issuerToken.Generate("hello", test.UserID.String())
		require.NoError(t, err)
		require.NotEmpty(t, tkn)

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidIssuer)
	})

	t.Run("disabled config", func(t *testing.T) {
		token := jwt.NewToken(nil, test.FS, gen)
		require.Nil(t, token)
	})
}

func TestVerifyPreservesKeyError(t *testing.T) {
	cfg := test.NewToken()
	cfg.JWT.Keys.Get(cfg.JWT.Key).Public = ""
	tkn := jwt.NewToken(cfg.JWT, test.FS, uuid.NewGenerator())

	raw, err := tkn.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	sub, err := tkn.Verify(raw, "hello")
	require.Empty(t, sub)
	require.ErrorIs(t, err, jwt.ErrTokenUnverifiable)
	require.NotErrorIs(t, err, errors.ErrInvalidMatch)
}

func TestTokenRejectsInvalidSignature(t *testing.T) {
	cfg := test.NewToken()
	token := jwt.NewToken(cfg.JWT, test.FS, uuid.NewGenerator())

	_, private, err := ed25519.NewGenerator(test.Rand).Generate()
	require.NoError(t, err)

	wrongCfg := cloneConfig(cfg.JWT)
	wrongCfg.Keys = keys.Map{
		wrongCfg.Key: {
			Config: &ed25519.Config{
				Public:  test.NewEd25519().Public,
				Private: private,
			},
		},
	}
	wrong := jwt.NewToken(wrongCfg, test.FS, uuid.NewGenerator())

	tkn, err := wrong.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	sub, err := token.Verify(tkn, "hello")
	require.Empty(t, sub)
	require.ErrorIs(t, err, jwt.ErrTokenSignatureInvalid)
	require.ErrorIs(t, err, errors.ErrInvalidMatch)
}

func TestTokenRejectsInvalidKeyID(t *testing.T) {
	cfg := test.NewToken()
	gen := uuid.NewGenerator()
	token := jwt.NewToken(cfg.JWT, test.FS, gen)

	t.Run("unexpected key id", func(t *testing.T) {
		wrongCfg := cloneConfig(cfg.JWT)
		wrongCfg.Key = "test"
		wrongCfg.Keys = keys.Map{
			"test": cfg.JWT.Keys.Get(cfg.JWT.Key),
		}
		wrong := jwt.NewToken(wrongCfg, test.FS, gen)

		tkn, err := wrong.Generate("hello", test.UserID.String())
		require.NoError(t, err)
		require.NotEmpty(t, tkn)

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidKeyID)
	})

	t.Run("missing key id", func(t *testing.T) {
		tkn := signedJWT(t, cfg.JWT, func(header map[string]any) {
			delete(header, "kid")
		}, nil)

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidKeyID)
	})

	t.Run("empty key id", func(t *testing.T) {
		tkn := signedJWT(t, cfg.JWT, func(header map[string]any) {
			header["kid"] = ""
		}, nil)

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidKeyID)
	})

	t.Run("non string key id", func(t *testing.T) {
		tkn := signedJWT(t, cfg.JWT, func(header map[string]any) {
			header["kid"] = 123
		}, nil)

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidKeyID)
	})
}

func TestRejectsInvalidRequiredClaims(t *testing.T) {
	cfg := test.NewToken()
	token := jwt.NewToken(cfg.JWT, test.FS, uuid.NewGenerator())

	t.Run("empty subject", func(t *testing.T) {
		tkn, err := token.Generate("hello", strings.Empty)
		require.NoError(t, err)

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.ErrorIs(t, err, errors.ErrInvalidSubject)
	})

	tests := []struct {
		claims func(*jwt.RegisteredClaims)
		name   string
	}{
		{
			name: "missing expiration",
			claims: func(claims *jwt.RegisteredClaims) {
				claims.ExpiresAt = nil
			},
		},
		{
			name: "missing issued at",
			claims: func(claims *jwt.RegisteredClaims) {
				claims.IssuedAt = nil
			},
		},
		{
			name: "missing not before",
			claims: func(claims *jwt.RegisteredClaims) {
				claims.NotBefore = nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tkn := signedJWT(t, cfg.JWT, nil, tt.claims)

			sub, err := token.Verify(tkn, "hello")
			require.Empty(t, sub)
			require.ErrorIs(t, err, errors.ErrInvalidTime)
		})
	}
}

func TestRejectsInvalidLifetimeExceedsConfig(t *testing.T) {
	cfg := test.NewToken()
	gen := uuid.NewGenerator()
	generatorCfg := cloneConfig(cfg.JWT)
	generatorCfg.Expiration = time.Hour
	verifierCfg := cloneConfig(cfg.JWT)
	verifierCfg.Expiration = time.Minute
	generator := jwt.NewToken(generatorCfg, test.FS, gen)
	verifierToken := jwt.NewToken(verifierCfg, test.FS, gen)

	tkn, err := generator.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	sub, err := verifierToken.Verify(tkn, "hello")
	require.Empty(t, sub)
	require.ErrorIs(t, err, errors.ErrInvalidTime)
}

func TestRejectsInvalidVerifyExpirationConfig(t *testing.T) {
	cfg := test.NewToken()
	gen := uuid.NewGenerator()
	generator := jwt.NewToken(cfg.JWT, test.FS, gen)
	verifierCfg := cloneConfig(cfg.JWT)
	verifierCfg.Expiration = 0
	verifierToken := jwt.NewToken(verifierCfg, test.FS, gen)

	tkn, err := generator.Generate("hello", test.UserID.String())
	require.NoError(t, err)

	sub, err := verifierToken.Verify(tkn, "hello")
	require.Empty(t, sub)
	require.ErrorIs(t, err, errors.ErrInvalidConfig)
}

func TestInvalidConfigDoesNotPanic(t *testing.T) {
	cfg := test.NewToken()
	gen := uuid.NewGenerator()

	t.Run("generate without private key", func(t *testing.T) {
		noPrivate := cloneConfig(cfg.JWT)
		noPrivate.Keys = keys.Map{
			noPrivate.Key: &keys.Config{Config: &ed25519.Config{Public: test.NewEd25519().Public}},
		}
		token := jwt.NewToken(noPrivate, test.FS, gen)

		tkn, err := token.Generate("hello", test.UserID.String())
		require.Empty(t, tkn)
		require.Error(t, err)
	})

	t.Run("generate without generator", func(t *testing.T) {
		token := jwt.NewToken(cfg.JWT, test.FS, nil)

		tkn, err := token.Generate("hello", test.UserID.String())
		require.Empty(t, tkn)
		require.ErrorIs(t, err, errors.ErrInvalidConfig)
	})

	t.Run("verify without public key", func(t *testing.T) {
		valid := jwt.NewToken(cfg.JWT, test.FS, gen)
		tkn, err := valid.Generate("hello", test.UserID.String())
		require.NoError(t, err)

		noPublic := cloneConfig(cfg.JWT)
		noPublic.Keys = keys.Map{
			noPublic.Key: &keys.Config{Config: &ed25519.Config{Private: test.NewEd25519().Private}},
		}
		token := jwt.NewToken(noPublic, test.FS, gen)

		sub, err := token.Verify(tkn, "hello")
		require.Empty(t, sub)
		require.Error(t, err)
	})
}

func TestInvalidGenerateConfigDoesNotPanic(t *testing.T) {
	cfg := test.NewToken()
	gen := uuid.NewGenerator()

	for _, tt := range []struct {
		config *jwt.Config
		name   string
	}{
		{
			name: "generate without issuer",
			config: &jwt.Config{
				Key:        cfg.JWT.Key,
				Keys:       cfg.JWT.Keys,
				Expiration: cfg.JWT.Expiration,
			},
		},
		{
			name: "generate without key",
			config: &jwt.Config{
				Issuer:     cfg.JWT.Issuer,
				Keys:       cfg.JWT.Keys,
				Expiration: cfg.JWT.Expiration,
			},
		},
		{
			name: "generate without expiration",
			config: &jwt.Config{
				Issuer: cfg.JWT.Issuer,
				Key:    cfg.JWT.Key,
				Keys:   cfg.JWT.Keys,
			},
		},
		{
			name: "generate with negative expiration",
			config: &jwt.Config{
				Issuer:     cfg.JWT.Issuer,
				Key:        cfg.JWT.Key,
				Keys:       cfg.JWT.Keys,
				Expiration: -time.Second,
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			token := jwt.NewToken(tt.config, test.FS, gen)

			tkn, err := token.Generate("hello", test.UserID.String())
			require.Empty(t, tkn)
			require.ErrorIs(t, err, errors.ErrInvalidConfig)
		})
	}
}

func TestInvalidPrivateKeyDoesNotPanic(t *testing.T) {
	cfg := test.NewToken()
	badPrivate := cloneConfig(cfg.JWT)
	badPrivate.Keys = keys.Map{
		badPrivate.Key: &keys.Config{Config: &ed25519.Config{
			Public:  test.NewEd25519().Public,
			Private: "short",
		}},
	}
	token := jwt.NewToken(badPrivate, test.FS, uuid.NewGenerator())

	tkn, err := token.Generate("hello", test.UserID.String())
	require.Empty(t, tkn)
	require.Error(t, err)
}

func signedJWT(
	t *testing.T,
	cfg *jwt.Config,
	header func(map[string]any),
	claimsFunc func(*jwt.RegisteredClaims),
) []byte {
	t.Helper()

	signer, err := cfg.Keys.Get(cfg.Key).Signer(test.PEM)
	require.NoError(t, err)

	now := time.Now()
	claims := &jwt.RegisteredClaims{
		ExpiresAt: &jwt.NumericDate{Time: now.Add(cfg.Expiration.Duration())},
		ID:        "test-id",
		IssuedAt:  &jwt.NumericDate{Time: now},
		Issuer:    cfg.Issuer,
		NotBefore: &jwt.NumericDate{Time: now},
		Audience:  []string{"hello"},
		Subject:   test.UserID.String(),
	}
	if claimsFunc != nil {
		claimsFunc(claims)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	token.Header["kid"] = cfg.Key
	if header != nil {
		header(token.Header)
	}

	tkn, err := token.SignedString(signer.PrivateKey)
	require.NoError(t, err)

	return strings.Bytes(tkn)
}

func cloneConfig(cfg *jwt.Config) *jwt.Config {
	return &jwt.Config{
		Issuer:     cfg.Issuer,
		Key:        cfg.Key,
		Keys:       cfg.Keys,
		Expiration: cfg.Expiration,
		Leeway:     cfg.Leeway,
	}
}
