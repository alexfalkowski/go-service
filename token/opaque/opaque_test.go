package opaque_test

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	tokenerrors "github.com/alexfalkowski/go-service/v3/token/errors"
	"github.com/alexfalkowski/go-service/v3/token/opaque"
	"github.com/stretchr/testify/require"
)

func TestGenerateReturnsBearerAndDigest(t *testing.T) {
	const prefix = "example_eu_reports.v1_"
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, "example_eu")

	bearer, digest, err := issuer.Generate("reports.v1", test.Rand)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(bearer, prefix))
	require.Len(t, strings.TrimPrefix(bearer, prefix), 43, "32 bytes of unpadded base64url")
	require.Equal(t, fmt.Sprintf("%x", sha256.Sum256([]byte(bearer))), digest)
}

func TestDigestRoundTripsHex(t *testing.T) {
	digest := strings.Repeat("ab", sha256.Size)
	var hash opaque.Digest
	require.NoError(t, hash.UnmarshalText([]byte(digest)))

	encoded, err := hash.MarshalText()
	require.NoError(t, err)
	require.Equal(t, digest, string(encoded))
}

func TestIssuedTokenVerifiesForItsTargetService(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, "example_eu")
	bearer, digest, err := issuer.Generate("reports.v1", test.Rand)
	require.NoError(t, err)
	cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports.v1", digest)}}
	require.NoError(t, cfg.Tokens.Validate())

	target := opaque.NewToken(cfg, "example_eu")
	_, err = target.Verify(bearer)
	require.NoError(t, err)

	other := opaque.NewToken(cfg, "example_us")
	assertInvalidToken(t, other, bearer)
}

func TestTokenReturnsSubjectForMatchingToken(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, "example")
	reports, reportsDigest, err := issuer.Generate("reports", test.Rand)
	require.NoError(t, err)
	audit, auditDigest, err := issuer.Generate("audit", test.Rand)
	require.NoError(t, err)

	auditRecord := tokenConfig(t, "audit", auditDigest)
	auditRecord.Subject = "service:audit"
	cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports", reportsDigest), auditRecord}}
	require.NoError(t, cfg.Tokens.Validate())
	v := opaque.NewToken(cfg, "example")

	subject, err := v.Verify(reports)
	require.NoError(t, err)
	require.Equal(t, "service:reporting", subject)

	subject, err = v.Verify(audit)
	require.NoError(t, err)
	require.Equal(t, "service:audit", subject)
}

func TestTokenRejectsInvalidTokens(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, "example")
	bearer, digest, err := issuer.Generate("reports", test.Rand)
	require.NoError(t, err)
	replacement, _, err := issuer.Generate("reports", test.Rand)
	require.NoError(t, err)
	cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports", digest)}}
	require.NoError(t, cfg.Tokens.Validate())
	v := opaque.NewToken(cfg, "example")

	for _, tt := range []struct{ name, bearer string }{
		{name: "unknown ID", bearer: "example_unknown_" + strings.TrimPrefix(bearer, "example_reports_")},
		{name: "different secret for the same ID", bearer: replacement},
		{name: "missing secret", bearer: "example_reports"},
		{name: "digest", bearer: digest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertInvalidToken(t, v, tt.bearer)
		})
	}
}

func TestTokenRequiresCanonicalSecretEvenWhenDigestMatches(t *testing.T) {
	secret := "__________________________________________8"
	for _, tt := range []struct{ name, secret string }{
		{name: "padding", secret: secret + "="},
		{name: "short", secret: secret[1:]},
		{name: "nonzero trailing bits", secret: secret[:len(secret)-1] + "9"},
		{name: "standard base64", secret: "/" + secret[1:]},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bearer := "example_reports_" + tt.secret
			digest := fmt.Sprintf("%x", sha256.Sum256([]byte(bearer)))
			cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports", digest)}}
			require.NoError(t, cfg.Tokens.Validate())
			v := opaque.NewToken(cfg, "example")

			assertInvalidToken(t, v, bearer)
		})
	}
}

func TestTokenRejectsTokensAtExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, "example")
		bearer, digest, err := issuer.Generate("reports", test.Rand)
		require.NoError(t, err)
		cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports", digest)}}
		cfg.Tokens[0].ExpiresAt = new(time.Now().Add(time.Second.Duration()))
		require.NoError(t, cfg.Tokens.Validate())
		v := opaque.NewToken(cfg, "example")
		subject, err := v.Verify(bearer)
		require.NoError(t, err)
		require.Equal(t, "service:reporting", subject)

		time.Sleep(time.Second)
		assertInvalidToken(t, v, bearer)
	})
}

func TestReloadingRegistryRevokesOnlyRemovedID(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, "example")
	old, oldDigest, err := issuer.Generate("reports-old", test.Rand)
	require.NoError(t, err)
	next, nextDigest, err := issuer.Generate("reports-new", test.Rand)
	require.NoError(t, err)
	cfg := &opaque.Config{Tokens: opaque.Tokens{
		tokenConfig(t, "reports-new", nextDigest),
		tokenConfig(t, "reports-old", oldDigest),
	}}
	require.NoError(t, cfg.Tokens.Validate())
	v := opaque.NewToken(cfg, "example")

	for _, bearer := range []string{old, next} {
		subject, err := v.Verify(bearer)
		require.NoError(t, err)
		require.Equal(t, "service:reporting", subject)
	}

	cfg = &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports-new", nextDigest)}}
	require.NoError(t, cfg.Tokens.Validate())
	restarted := opaque.NewToken(cfg, "example")
	assertInvalidToken(t, restarted, old)
	subject, err := restarted.Verify(next)
	require.NoError(t, err)
	require.Equal(t, "service:reporting", subject)
	_, err = v.Verify(old)
	require.NoError(t, err, "the original instance retains its startup registry")
}

func TestTokenWithNoConfiguredTokens(t *testing.T) {
	require.Nil(t, opaque.NewToken(nil, "example"))

	cfg := &opaque.Config{Tokens: opaque.Tokens{}}
	require.NoError(t, cfg.Tokens.Validate())
	empty := opaque.NewToken(cfg, "example")
	require.NotNil(t, empty)
	assertInvalidToken(t, empty, "example_reports_"+strings.Repeat("A", 43))
}

func TestTokensRejectInvalidConfigWithoutDisclosingContents(t *testing.T) {
	const marker = "credential-material"
	digest := make(opaque.Digest, sha256.Size)
	valid := opaque.TokenConfig{ID: marker, Subject: "service:reporting", Hash: digest}
	for _, tt := range []struct {
		name   string
		tokens opaque.Tokens
	}{
		{name: "missing tokens"},
		{name: "missing ID", tokens: opaque.Tokens{{Subject: valid.Subject, Hash: digest}}},
		{name: "blank ID", tokens: opaque.Tokens{{ID: "  ", Subject: valid.Subject, Hash: digest}}},
		{name: "ID containing separator", tokens: opaque.Tokens{{ID: "reports_old", Subject: valid.Subject, Hash: digest}}},
		{name: "duplicate IDs", tokens: opaque.Tokens{valid, valid}},
		{name: "empty subject", tokens: opaque.Tokens{{ID: valid.ID, Subject: "   ", Hash: digest}}},
		{name: "missing hash", tokens: opaque.Tokens{{ID: valid.ID, Subject: valid.Subject}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.tokens.Validate()
			require.ErrorIs(t, err, tokenerrors.ErrInvalidConfig)
			require.NotContains(t, err.Error(), marker)
		})
	}
}

func TestTokenConfigRejectsMalformedFields(t *testing.T) {
	for _, tt := range []struct{ name, field string }{
		{name: "short hash", field: `"hash":"abcd"`},
		{name: "nonhex hash", field: `"hash":"` + strings.Repeat("z", 64) + `"`},
		{name: "malformed expiry", field: `"expires_at":"invalid-date"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var cfg opaque.TokenConfig
			require.Error(t, json.Unmarshal([]byte("{"+tt.field+"}"), &cfg))
		})
	}
}

func TestGenerateRejectsMissingOrFailedGenerator(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, "example")

	bearer, digest, err := issuer.Generate("reports", nil)
	require.ErrorIs(t, err, tokenerrors.ErrInvalidConfig)
	require.Empty(t, bearer)
	require.Empty(t, digest)

	bearer, digest, err = issuer.Generate("reports", test.ErrRand)
	require.ErrorIs(t, err, test.ErrFailed)
	require.Empty(t, bearer)
	require.Empty(t, digest)
}

func tokenConfig(t *testing.T, id, digest string) opaque.TokenConfig {
	t.Helper()
	var hash opaque.Digest
	require.NoError(t, hash.UnmarshalText([]byte(digest)))
	return opaque.TokenConfig{ID: id, Subject: "service:reporting", Hash: hash}
}

func assertInvalidToken(t *testing.T, verifier *opaque.Token, bearer string) {
	t.Helper()
	subject, err := verifier.Verify(bearer)
	require.ErrorIs(t, err, tokenerrors.ErrInvalidMatch)
	require.Empty(t, subject)
}
