package opaque_test

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	tokenerrors "github.com/alexfalkowski/go-service/v4/transport/token/errors"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/require"
)

const header = "id,subject,hash,expires_at\n"

func TestOpaqueRegistryVerifiesProvisionedCredential(t *testing.T) {
	bearer := test.OpaqueToken("reports")
	t.Setenv("REPORTS_TOKENS", header+"reports,reporting,"+bearerDigest(bearer)+",")
	cfg := &opaque.Config{Registry: &opaque.RegistryConfig{Kind: "csv", Source: "env:REPORTS_TOKENS"}}
	require.NoError(t, test.Validator.Struct(cfg))
	provider, err := opaque.NewProvider(test.FS, cfg.Registry)
	require.NoError(t, err)
	tkn := opaque.NewToken(cfg, test.FS, provider, test.Name)

	sub, err := tkn.Verify([]byte(bearer), "GET /reports")
	require.NoError(t, err)
	require.Equal(t, "reporting", sub)

	issued, err := tkn.Generate("GET /reports", sub)
	require.ErrorIs(t, err, tokenerrors.ErrInvalidConfig)
	require.Empty(t, issued)
}

func TestGenerateReadsProvisionedOpaqueBearer(t *testing.T) {
	path := test.FS.Join(t.TempDir(), "bearer")
	cfg := test.NewOpaqueClientToken("file:" + path)
	tkn := opaque.NewToken(cfg.Opaque, test.FS, nil, "client")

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
	tkn := opaque.NewToken(cfg.Opaque, test.FS, nil, "client")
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
			require.ErrorIs(t, err, tokenerrors.ErrInvalidConfig)
			require.NotContains(t, err.Error(), "credential-material")
			require.Empty(t, issued)
		})
	}
}

func TestTokenVerifiesForItsTargetService(t *testing.T) {
	bearer := "example_eu_reports.v1_" + strings.Repeat("A", 43)
	provider := registry(t, "reports.v1,service:reporting,"+strings.ToUpper(bearerDigest(bearer))+",")
	target := opaque.NewToken(&opaque.Config{}, test.FS, provider, "example_eu")
	_, err := target.Verify(strings.Bytes(bearer), "GET /reports")
	require.NoError(t, err)

	other := opaque.NewToken(&opaque.Config{}, test.FS, provider, "example_us")
	assertInvalidToken(t, other, bearer)
}

func TestTokenReturnsMatchingSubjectAfterRegistryRemoval(t *testing.T) {
	reports := test.OpaqueToken("reports")
	audit := test.OpaqueToken("audit")

	base := memfs.New()
	data := header + "reports,service:reporting," + bearerDigest(reports) + ",\r\naudit,\"service:audit,eu\"," + bearerDigest(audit) + ",\r\n"
	require.NoError(t, base.WriteFile("/tokens.csv", strings.Bytes(data), 0o600))
	provider, err := opaque.NewProvider(&os.FS{VFS: base}, &opaque.RegistryConfig{Kind: "csv", Source: "file:/tokens.csv"})
	require.NoError(t, err)
	require.NoError(t, base.Remove("/tokens.csv"))
	v := opaque.NewToken(&opaque.Config{}, test.FS, provider, test.Name)

	subject, err := v.Verify(strings.Bytes(reports), "GET /reports")
	require.NoError(t, err)
	require.Equal(t, "service:reporting", subject)

	subject, err = v.Verify(strings.Bytes(audit), "GET /reports")
	require.NoError(t, err)
	require.Equal(t, "service:audit,eu", subject)
}

func TestTokenRejectsInvalidTokens(t *testing.T) {
	digest := bearerDigest(test.OpaqueToken("reports"))
	provider := registry(t, "reports,service:reporting,"+digest+",")
	v := opaque.NewToken(&opaque.Config{}, test.FS, provider, test.Name)

	for _, tt := range []struct{ name, bearer string }{
		{name: "unknown ID", bearer: test.OpaqueToken("unknown")},
		{name: "different secret for the same ID", bearer: "test_reports_B" + strings.Repeat("A", 42)},
		{name: "missing secret", bearer: "test_reports"},
		{name: "digest", bearer: digest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertInvalidToken(t, v, tt.bearer)
		})
	}
}

func TestLastRegistryEntryWins(t *testing.T) {
	old := test.OpaqueToken("reports")
	current := "test_reports_B" + strings.Repeat("A", 42)
	digest := bearerDigest(current)

	for _, tt := range []struct{ name, hash string }{
		{"replacement", digest},
		{"malformed digest", "invalid"},
		{"missing digest", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			provider := registry(t, "reports,old,"+bearerDigest(old)+",", "reports,current,"+tt.hash+",")
			v := opaque.NewToken(&opaque.Config{}, test.FS, provider, test.Name)
			assertInvalidToken(t, v, old)
			if tt.hash != digest {
				assertInvalidToken(t, v, current)
				return
			}
			subject, err := v.Verify(strings.Bytes(current), "GET /reports")
			require.NoError(t, err)
			require.Equal(t, "current", subject)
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
			bearer := "test_reports_" + tt.secret
			digest := bearerDigest(bearer)
			provider := registry(t, "reports,service:reporting,"+digest+",")
			v := opaque.NewToken(&opaque.Config{}, test.FS, provider, test.Name)

			assertInvalidToken(t, v, bearer)
		})
	}
}

func TestTokenRejectsTokensAtExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bearer := test.OpaqueToken("reports")
		expiry := time.Now().Add(time.Second.Duration()).UTC().Format(time.RFC3339)
		provider := registry(t, "reports,service:reporting,"+bearerDigest(bearer)+","+expiry)
		v := opaque.NewToken(&opaque.Config{}, test.FS, provider, test.Name)
		subject, err := v.Verify(strings.Bytes(bearer), "GET /reports")
		require.NoError(t, err)
		require.Equal(t, "service:reporting", subject)

		time.Sleep(time.Second)
		assertInvalidToken(t, v, bearer)
	})
}

func TestReloadingRegistryRevokesOnlyRemovedID(t *testing.T) {
	old := test.OpaqueToken("reports-old")
	next := test.OpaqueToken("reports-new")
	nextRow := "reports-new,service:reporting," + bearerDigest(next) + ","
	provider := registry(t, nextRow, "reports-old,service:reporting,"+bearerDigest(old)+",")
	v := opaque.NewToken(&opaque.Config{}, test.FS, provider, test.Name)

	for _, bearer := range []string{old, next} {
		subject, err := v.Verify(strings.Bytes(bearer), "GET /reports")
		require.NoError(t, err)
		require.Equal(t, "service:reporting", subject)
	}

	provider = registry(t, nextRow)
	restarted := opaque.NewToken(&opaque.Config{}, test.FS, provider, test.Name)
	assertInvalidToken(t, restarted, old)
	subject, err := restarted.Verify(strings.Bytes(next), "GET /reports")
	require.NoError(t, err)
	require.Equal(t, "service:reporting", subject)
	_, err = v.Verify(strings.Bytes(old), "GET /reports")
	require.NoError(t, err, "the original instance retains its startup registry")
}

func TestTokenWithNoConfiguredTokens(t *testing.T) {
	require.Nil(t, opaque.NewToken(nil, test.FS, nil, test.Name))
	client := opaque.NewToken(&opaque.Config{}, test.FS, nil, test.Name)
	assertInvalidToken(t, client, test.OpaqueToken("reports"))

	for _, data := range []string{"", header} {
		t.Setenv("OPAQUE_TOKENS", data)
		provider, err := opaque.NewProvider(test.FS, &opaque.RegistryConfig{Kind: "csv", Source: "env:OPAQUE_TOKENS"})
		require.NoError(t, err)
		empty := opaque.NewToken(&opaque.Config{}, test.FS, provider, test.Name)
		require.NotNil(t, empty)
		assertInvalidToken(t, empty, test.OpaqueToken("reports"))
	}
}

func TestTokensRejectInvalidConfigWithoutDisclosingContents(t *testing.T) {
	const marker = "credential-material"
	assertInvalidRegistry := func(t *testing.T, source string) {
		t.Helper()
		provider, err := opaque.NewProvider(test.FS, &opaque.RegistryConfig{Kind: "csv", Source: source})
		require.ErrorIs(t, err, tokenerrors.ErrInvalidConfig)
		require.NotContains(t, err.Error(), marker)
		require.NotContains(t, err.Error(), source)
		require.Nil(t, provider)
	}

	digest := strings.Repeat("ab", sha256.Size)
	valid := marker + ",service:reporting," + digest + ","
	for _, tt := range []struct{ name, data string }{
		{"missing header", valid},
		{"wrong header", "subject,id,hash,expires_at\n" + valid},
		{"missing column", header + strings.TrimSuffix(valid, ",")},
		{"extra column", header + valid + ",extra"},
		{"bad quoting", header + "\"" + valid},
		{"missing ID", header + ",reporting," + digest + ","},
		{"blank ID", header + "  ,reporting," + digest + ","},
		{"blank subject", header + "reports,   ," + digest + ","},
		{"malformed expiry", header + valid + marker},
		{"non-UTC expiry", header + valid + "2030-01-01T12:00:00+01:00"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OPAQUE_TOKENS", tt.data)
			assertInvalidRegistry(t, "env:OPAQUE_TOKENS")
		})
	}

	t.Run("unsupported kind", func(t *testing.T) {
		provider, err := opaque.NewProvider(test.FS, &opaque.RegistryConfig{Kind: marker, Source: "env:OPAQUE_TOKENS"})
		require.ErrorIs(t, err, tokenerrors.ErrInvalidConfig)
		require.NotContains(t, err.Error(), marker)
		require.Nil(t, provider)
	})
	t.Run("literal", func(t *testing.T) {
		assertInvalidRegistry(t, header+valid)
	})
	t.Run("missing file", func(t *testing.T) {
		assertInvalidRegistry(t, "file:"+test.FS.Join(t.TempDir(), marker))
	})
	t.Run("missing variable", func(t *testing.T) {
		t.Setenv(marker, "")
		require.NoError(t, os.Unsetenv(marker))
		assertInvalidRegistry(t, "env:"+marker)
	})
}

func bearerDigest(bearer string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(bearer)))
}

func registry(t *testing.T, rows ...string) opaque.Provider {
	t.Helper()
	t.Setenv("OPAQUE_TOKENS", header+strings.Join("\n", rows...))
	provider, err := opaque.NewProvider(test.FS, &opaque.RegistryConfig{Kind: "csv", Source: "env:OPAQUE_TOKENS"})
	require.NoError(t, err)
	return provider
}

func assertInvalidToken(t *testing.T, verifier *opaque.Token, bearer string) {
	t.Helper()
	subject, err := verifier.Verify(strings.Bytes(bearer), "GET /reports")
	require.ErrorIs(t, err, tokenerrors.ErrInvalidMatch)
	require.Empty(t, subject)
}
