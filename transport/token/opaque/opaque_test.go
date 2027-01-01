package opaque_test

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/alexfalkowski/go-service/v4/encoding/json"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	tokenerrors "github.com/alexfalkowski/go-service/v4/transport/token/errors"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/require"
)

func TestGenerateReturnsBearerAndDigest(t *testing.T) {
	const prefix = "example_eu_reports.v1_"
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, test.FS, "example_eu")

	bearer, digest, err := issuer.Generate("reports.v1", test.Rand)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(bearer, prefix))
	require.Len(t, strings.TrimPrefix(bearer, prefix), 43, "32 bytes of unpadded base64url")
	require.Equal(t, fmt.Sprintf("%x", sha256.Sum256([]byte(bearer))), digest)
}

func TestTokensRejectInvalidHashesWithoutDisclosingContents(t *testing.T) {
	const marker = "credential-material"
	valid := tokenConfig("audit", strings.Repeat("AB", sha256.Size))
	dir := t.TempDir()
	empty := test.FS.Join(dir, "empty")
	malformed := test.FS.Join(dir, "malformed")
	require.NoError(t, test.FS.WriteFile(empty, nil, 0o600))
	require.NoError(t, test.FS.WriteFile(malformed, []byte(marker), 0o600))
	t.Setenv("MISSING_HASH", strings.Empty)
	require.NoError(t, os.Unsetenv("MISSING_HASH"))
	t.Setenv("EMPTY_HASH", strings.Empty)
	t.Setenv("INVALID_HASH", marker)
	t.Setenv("PADDED_HASH", valid.Hash+"\n")

	for _, tt := range []struct{ name, source string }{
		{name: "missing file", source: "file:" + test.FS.Join(dir, marker)},
		{name: "directory", source: "file:" + dir},
		{name: "empty file", source: "file:" + empty},
		{name: "malformed file", source: "file:" + malformed},
		{name: "missing environment variable", source: "env:MISSING_HASH"},
		{name: "empty environment variable", source: "env:EMPTY_HASH"},
		{name: "malformed environment variable", source: "env:INVALID_HASH"},
		{name: "untrimmed environment variable", source: "env:PADDED_HASH"},
		{name: "short hash", source: "abcd"},
		{name: "nonhex hash", source: strings.Repeat("z", 64)},
		{name: "malformed literal", source: marker},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tokens := opaque.Tokens{valid, tokenConfig("reports", tt.source)}
			err := tokens.Secrets(test.FS)
			require.ErrorIs(t, err, tokenerrors.ErrInvalidConfig)
			require.NotContains(t, err.Error(), marker)
			require.Equal(t, valid, tokens[0], "failed resolution must leave earlier records unchanged")
		})
	}
}

func TestIssuedTokenVerifiesForItsTargetService(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, test.FS, "example_eu")
	bearer, digest, err := issuer.Generate("reports.v1", test.Rand)
	require.NoError(t, err)
	cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig("reports.v1", strings.ToUpper(digest))}}
	require.NoError(t, cfg.Tokens.Validate())
	target := opaque.NewToken(cfg, test.FS, "example_eu")
	_, err = target.Verify(bearer)
	require.NoError(t, err)

	other := opaque.NewToken(cfg, test.FS, "example_us")
	assertInvalidToken(t, other, bearer)
}

func TestTokenReturnsMatchingSubjectAfterHashSourcesChange(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, test.FS, "example")
	reports, reportsDigest, err := issuer.Generate("reports", test.Rand)
	require.NoError(t, err)
	audit, auditDigest, err := issuer.Generate("audit", test.Rand)
	require.NoError(t, err)

	base := memfs.New()
	require.NoError(t, base.WriteFile("/reports-token-hash", []byte(reportsDigest+"\n"), 0o600))
	t.Setenv("AUDIT_TOKEN_HASH", auditDigest)

	cfg := &opaque.Config{Tokens: opaque.Tokens{
		{ID: "reports", Subject: "service:reporting", Hash: "file:/reports-token-hash"},
		{ID: "audit", Subject: "service:audit", Hash: "env:AUDIT_TOKEN_HASH"},
	}}
	require.NoError(t, cfg.Tokens.Validate())
	v := opaque.NewToken(cfg, &os.FS{VFS: base}, "example")
	require.Equal(t, reportsDigest, cfg.Tokens[0].Hash)
	require.Equal(t, auditDigest, cfg.Tokens[1].Hash)

	require.NoError(t, base.Remove("/reports-token-hash"))
	t.Setenv("AUDIT_TOKEN_HASH", reportsDigest)

	subject, err := v.Verify(reports)
	require.NoError(t, err)
	require.Equal(t, "service:reporting", subject)

	subject, err = v.Verify(audit)
	require.NoError(t, err)
	require.Equal(t, "service:audit", subject)
}

func TestTokenRejectsInvalidTokens(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, test.FS, "example")
	bearer, digest, err := issuer.Generate("reports", test.Rand)
	require.NoError(t, err)
	replacement, _, err := issuer.Generate("reports", test.Rand)
	require.NoError(t, err)
	cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig("reports", digest)}}
	require.NoError(t, cfg.Tokens.Validate())
	v := opaque.NewToken(cfg, test.FS, "example")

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
			cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig("reports", digest)}}
			require.NoError(t, cfg.Tokens.Validate())
			v := opaque.NewToken(cfg, test.FS, "example")

			assertInvalidToken(t, v, bearer)
		})
	}
}

func TestTokenRejectsTokensAtExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, test.FS, "example")
		bearer, digest, err := issuer.Generate("reports", test.Rand)
		require.NoError(t, err)
		cfg := &opaque.Config{Tokens: opaque.Tokens{tokenConfig("reports", digest)}}
		cfg.Tokens[0].ExpiresAt = new(time.Now().Add(time.Second.Duration()))
		require.NoError(t, cfg.Tokens.Validate())
		v := opaque.NewToken(cfg, test.FS, "example")
		subject, err := v.Verify(bearer)
		require.NoError(t, err)
		require.Equal(t, "service:reporting", subject)

		time.Sleep(time.Second)
		assertInvalidToken(t, v, bearer)
	})
}

func TestReloadingRegistryRevokesOnlyRemovedID(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, test.FS, "example")
	old, oldDigest, err := issuer.Generate("reports-old", test.Rand)
	require.NoError(t, err)
	next, nextDigest, err := issuer.Generate("reports-new", test.Rand)
	require.NoError(t, err)
	cfg := &opaque.Config{Tokens: opaque.Tokens{
		tokenConfig("reports-new", nextDigest),
		tokenConfig("reports-old", oldDigest),
	}}
	require.NoError(t, cfg.Tokens.Validate())
	v := opaque.NewToken(cfg, test.FS, "example")

	for _, bearer := range []string{old, next} {
		subject, err := v.Verify(bearer)
		require.NoError(t, err)
		require.Equal(t, "service:reporting", subject)
	}

	cfg = &opaque.Config{Tokens: opaque.Tokens{tokenConfig("reports-new", nextDigest)}}
	require.NoError(t, cfg.Tokens.Validate())
	restarted := opaque.NewToken(cfg, test.FS, "example")
	assertInvalidToken(t, restarted, old)
	subject, err := restarted.Verify(next)
	require.NoError(t, err)
	require.Equal(t, "service:reporting", subject)
	_, err = v.Verify(old)
	require.NoError(t, err, "the original instance retains its startup registry")
}

func TestTokenWithNoConfiguredTokens(t *testing.T) {
	require.Nil(t, opaque.NewToken(nil, test.FS, "example"))

	cfg := &opaque.Config{Tokens: opaque.Tokens{}}
	require.NoError(t, cfg.Tokens.Validate())
	empty := opaque.NewToken(cfg, test.FS, "example")
	require.NotNil(t, empty)
	assertInvalidToken(t, empty, "example_reports_"+strings.Repeat("A", 43))
}

func TestTokensRejectInvalidConfigWithoutDisclosingContents(t *testing.T) {
	const marker = "credential-material"
	digest := strings.Repeat("ab", sha256.Size)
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

func TestTokenConfigRejectsMalformedExpiry(t *testing.T) {
	var cfg opaque.TokenConfig
	require.Error(t, json.Unmarshal([]byte(`{"expires_at":"invalid-date"}`), &cfg))
}

func TestGenerateRejectsMissingOrFailedGenerator(t *testing.T) {
	issuer := opaque.NewToken(&opaque.Config{Tokens: opaque.Tokens{}}, test.FS, "example")

	bearer, digest, err := issuer.Generate("reports", nil)
	require.ErrorIs(t, err, tokenerrors.ErrInvalidConfig)
	require.Empty(t, bearer)
	require.Empty(t, digest)

	bearer, digest, err = issuer.Generate("reports", test.ErrRand)
	require.ErrorIs(t, err, test.ErrFailed)
	require.Empty(t, bearer)
	require.Empty(t, digest)
}

func tokenConfig(id, source string) opaque.TokenConfig {
	return opaque.TokenConfig{ID: id, Subject: "service:reporting", Hash: source}
}

func assertInvalidToken(t *testing.T, verifier *opaque.Token, bearer string) {
	t.Helper()
	subject, err := verifier.Verify(bearer)
	require.ErrorIs(t, err, tokenerrors.ErrInvalidMatch)
	require.Empty(t, subject)
}
