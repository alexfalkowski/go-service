package opaque_test

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/alexfalkowski/go-service/v3/crypto/rand"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-service/v3/token"
	tokenerrors "github.com/alexfalkowski/go-service/v3/token/errors"
	"github.com/alexfalkowski/go-service/v3/token/opaque"
	"github.com/stretchr/testify/require"
)

func TestGenerateReturnsBearerAndDigest(t *testing.T) {
	const prefix = "example_eu_reports.v1_"
	gen := rand.NewGenerator(rand.NewReader())

	bearer, digest, err := opaque.Generate("example_eu", "reports.v1", gen)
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
	gen := rand.NewGenerator(rand.NewReader())
	bearer, digest, err := opaque.Generate("example_eu", "reports.v1", gen)
	require.NoError(t, err)
	cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports.v1", digest)}}
	require.NoError(t, cfg.Tokens.Validate())

	target := opaque.NewVerifier(cfg, "example_eu")
	_, err = target.Verify([]byte(bearer), "")
	require.NoError(t, err)

	other := opaque.NewVerifier(cfg, "example_us")
	assertInvalidToken(t, other, bearer)
}

func TestVerifierReturnsSubjectForMatchingToken(t *testing.T) {
	gen := rand.NewGenerator(rand.NewReader())
	reports, reportsDigest, err := opaque.Generate("example", "reports", gen)
	require.NoError(t, err)
	audit, auditDigest, err := opaque.Generate("example", "audit", gen)
	require.NoError(t, err)

	auditRecord := tokenConfig(t, "audit", auditDigest)
	auditRecord.Subject = "service:audit"
	cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports", reportsDigest), auditRecord}}
	require.NoError(t, cfg.Tokens.Validate())
	v := opaque.NewVerifier(cfg, "example")

	subject, err := v.Verify([]byte(reports), "GET /reports")
	require.NoError(t, err)
	require.Equal(t, "service:reporting", subject)

	subject, err = v.Verify([]byte(audit), "GET /reports")
	require.NoError(t, err)
	require.Equal(t, "service:audit", subject)
}

func TestVerifierRejectsInvalidTokens(t *testing.T) {
	gen := rand.NewGenerator(rand.NewReader())
	bearer, digest, err := opaque.Generate("example", "reports", gen)
	require.NoError(t, err)
	replacement, _, err := opaque.Generate("example", "reports", gen)
	require.NoError(t, err)
	cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports", digest)}}
	require.NoError(t, cfg.Tokens.Validate())
	v := opaque.NewVerifier(cfg, "example")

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

func TestVerifierRequiresCanonicalSecretEvenWhenDigestMatches(t *testing.T) {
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
			v := opaque.NewVerifier(cfg, "example")

			assertInvalidToken(t, v, bearer)
		})
	}
}

func TestVerifierRejectsTokensAtExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gen := rand.NewGenerator(rand.NewReader())
		bearer, digest, err := opaque.Generate("example", "reports", gen)
		require.NoError(t, err)
		cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports", digest)}}
		cfg.Tokens[0].ExpiresAt = new(time.Now().Add(time.Second.Duration()))
		require.NoError(t, cfg.Tokens.Validate())
		v := opaque.NewVerifier(cfg, "example")
		subject, err := v.Verify([]byte(bearer), "")
		require.NoError(t, err)
		require.Equal(t, "service:reporting", subject)

		time.Sleep(time.Second)
		assertInvalidToken(t, v, bearer)
	})
}

func TestReloadingRegistryRevokesOnlyRemovedID(t *testing.T) {
	gen := rand.NewGenerator(rand.NewReader())
	old, oldDigest, err := opaque.Generate("example", "reports-old", gen)
	require.NoError(t, err)
	next, nextDigest, err := opaque.Generate("example", "reports-new", gen)
	require.NoError(t, err)
	cfg := &opaque.Config{Tokens: opaque.Tokens{
		tokenConfig(t, "reports-new", nextDigest),
		tokenConfig(t, "reports-old", oldDigest),
	}}
	require.NoError(t, cfg.Tokens.Validate())
	v := opaque.NewVerifier(cfg, "example")

	for _, bearer := range []string{old, next} {
		subject, err := v.Verify([]byte(bearer), "")
		require.NoError(t, err)
		require.Equal(t, "service:reporting", subject)
	}

	cfg = &opaque.Config{Tokens: opaque.Tokens{tokenConfig(t, "reports-new", nextDigest)}}
	require.NoError(t, cfg.Tokens.Validate())
	restarted := opaque.NewVerifier(cfg, "example")
	assertInvalidToken(t, restarted, old)
	subject, err := restarted.Verify([]byte(next), "")
	require.NoError(t, err)
	require.Equal(t, "service:reporting", subject)
	_, err = v.Verify([]byte(old), "")
	require.NoError(t, err, "the original instance retains its startup registry")
}

func TestVerifierWithNoConfiguredTokens(t *testing.T) {
	require.Nil(t, opaque.NewVerifier(nil, "example"))

	cfg := &opaque.Config{Tokens: opaque.Tokens{}}
	require.NoError(t, cfg.Tokens.Validate())
	empty := opaque.NewVerifier(cfg, "example")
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

func TestGeneratePropagatesEntropyErrors(t *testing.T) {
	gen := rand.NewGenerator(&test.ErrReaderCloser{})

	bearer, digest, err := opaque.Generate("example", "reports", gen)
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

func assertInvalidToken(t *testing.T, verifier token.Verifier, bearer string) {
	t.Helper()
	subject, err := verifier.Verify([]byte(bearer), "")
	require.ErrorIs(t, err, tokenerrors.ErrInvalidMatch)
	require.Empty(t, subject)
}
