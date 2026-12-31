package ed25519_test

import (
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/crypto/ed25519"
	"github.com/alexfalkowski/go-service/v4/crypto/errors"
	"github.com/alexfalkowski/go-service/v4/crypto/rand"
	"github.com/alexfalkowski/go-service/v4/crypto/rsa"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/stretchr/testify/require"
)

func TestGeneratorProducesUsableKeyPairOrReturnsEntropyError(t *testing.T) {
	gen := ed25519.NewGenerator(rand.NewGenerator(rand.NewReader()))
	pub, pri, err := gen.Generate()
	require.NoError(t, err)
	require.NotEmpty(t, pub)
	require.NotEmpty(t, pri)

	cfg := &ed25519.Config{Public: pub, Private: pri}

	signer, err := ed25519.NewSigner(test.PEM, cfg)
	require.NoError(t, err)

	verifier, err := ed25519.NewVerifier(test.PEM, cfg)
	require.NoError(t, err)

	sig, err := signer.Sign(strings.Bytes("test"))
	require.NoError(t, err)
	require.NoError(t, verifier.Verify(sig, strings.Bytes("test")))

	gen = ed25519.NewGenerator(test.ErrRand)
	pub, pri, err = gen.Generate()
	require.Error(t, err)
	require.Empty(t, pub)
	require.Empty(t, pri)
}

func TestSignerAndVerifierSignAndVerifyOrDisableWhenUnconfigured(t *testing.T) {
	cfg := test.NewEd25519()

	signer, err := ed25519.NewSigner(test.PEM, cfg)
	require.NoError(t, err)
	require.NotNil(t, signer.PrivateKey)

	verifier, err := ed25519.NewVerifier(test.PEM, cfg)
	require.NoError(t, err)
	require.NotNil(t, verifier.PublicKey)

	sig, err := signer.Sign(strings.Bytes("test"))
	require.NoError(t, err)
	require.NoError(t, verifier.Verify(sig, strings.Bytes("test")))

	signer, err = ed25519.NewSigner(nil, nil)
	require.NoError(t, err)
	require.Nil(t, signer)

	verifier, err = ed25519.NewVerifier(nil, nil)
	require.NoError(t, err)
	require.Nil(t, verifier)
}

func TestSignerAndVerifierRejectInvalidKeyConfiguration(t *testing.T) {
	signerTests := []struct {
		config *ed25519.Config
		name   string
	}{
		{name: "empty signer config", config: &ed25519.Config{}},
		{name: "empty signer private key", config: &ed25519.Config{Private: "env:ED25519_EMPTY"}},
		{name: "invalid signer private key", config: &ed25519.Config{Public: test.FilePath("secrets/ed25519_public"), Private: test.FilePath("secrets/ed25519_private_invalid")}},
	}

	t.Setenv("ED25519_EMPTY", "")

	for _, tt := range signerTests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ed25519.NewSigner(test.PEM, tt.config)
			if tt.name == "invalid signer private key" {
				require.Error(t, err)
				return
			}
			require.ErrorIs(t, err, errors.ErrMissingKey)
		})
	}

	verifierTests := []struct {
		config *ed25519.Config
		name   string
	}{
		{name: "empty verifier config", config: &ed25519.Config{}},
		{name: "empty verifier public key", config: &ed25519.Config{Public: "env:ED25519_EMPTY"}},
		{name: "invalid verifier public key", config: &ed25519.Config{Public: test.FilePath("secrets/ed25519_public_invalid"), Private: test.FilePath("secrets/ed25519_private")}},
	}

	for _, tt := range verifierTests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ed25519.NewVerifier(test.PEM, tt.config)
			if tt.name == "invalid verifier public key" {
				require.Error(t, err)
				return
			}
			require.ErrorIs(t, err, errors.ErrMissingKey)
		})
	}
}

func TestVerifierRejectsAlteredSignatureAndMessage(t *testing.T) {
	cfg := test.NewEd25519()

	signer, err := ed25519.NewSigner(test.PEM, cfg)
	require.NoError(t, err)

	verifier, err := ed25519.NewVerifier(test.PEM, cfg)
	require.NoError(t, err)

	sig, err := signer.Sign(strings.Bytes("test"))
	require.NoError(t, err)

	sig = append(sig, byte('w'))
	require.Error(t, verifier.Verify(sig, strings.Bytes("test")))

	sig, err = signer.Sign(strings.Bytes("test"))
	require.NoError(t, err)
	require.ErrorIs(t, verifier.Verify(sig, strings.Bytes("bob")), errors.ErrInvalidMatch)
}

func TestRejectsInvalidSignerPrivateKey(t *testing.T) {
	tests := []struct {
		signer *ed25519.Signer
		name   string
	}{
		{name: "nil signer", signer: nil},
		{name: "zero value signer", signer: &ed25519.Signer{}},
		{name: "short private key", signer: &ed25519.Signer{PrivateKey: []byte("short")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				sig []byte
				err error
			)
			require.NotPanics(t, func() {
				sig, err = tt.signer.Sign(strings.Bytes("test"))
			})
			require.Nil(t, sig)
			require.ErrorIs(t, err, errors.ErrInvalidKeySize)
		})
	}
}

func TestRejectsInvalidVerifierPublicKey(t *testing.T) {
	tests := []struct {
		verifier *ed25519.Verifier
		name     string
	}{
		{name: "nil verifier", verifier: nil},
		{name: "zero value verifier", verifier: &ed25519.Verifier{}},
		{name: "short public key", verifier: &ed25519.Verifier{PublicKey: []byte("short")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var err error
			require.NotPanics(t, func() {
				err = tt.verifier.Verify(strings.Bytes("sig"), strings.Bytes("test"))
			})
			require.ErrorIs(t, err, errors.ErrInvalidKeySize)
		})
	}
}

func TestSignerAndVerifierRejectUnsupportedKeyType(t *testing.T) {
	public, private, err := rsa.NewGenerator(rand.NewGenerator(rand.NewReader())).Generate()
	require.NoError(t, err)

	publicBlock, _ := pem.Decode([]byte(public))
	require.NotNil(t, publicBlock)

	publicKey, err := x509.ParsePKCS1PublicKey(publicBlock.Bytes)
	require.NoError(t, err)

	marshaledPublicKey, err := x509.MarshalPKIXPublicKey(publicKey)
	require.NoError(t, err)

	privateBlock, _ := pem.Decode([]byte(private))
	require.NotNil(t, privateBlock)

	privateKey, err := x509.ParsePKCS1PrivateKey(privateBlock.Bytes)
	require.NoError(t, err)

	marshaledPrivateKey, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)

	var verifierErr error
	require.NotPanics(t, func() {
		_, verifierErr = ed25519.NewVerifier(
			test.PEM,
			&ed25519.Config{
				Public:  bytes.String(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: marshaledPublicKey})),
				Private: test.FilePath("secrets/ed25519_private"),
			},
		)
	})
	require.ErrorIs(t, verifierErr, errors.ErrInvalidKeyType)

	var signerErr error
	require.NotPanics(t, func() {
		_, signerErr = ed25519.NewSigner(
			test.PEM,
			&ed25519.Config{
				Public:  test.FilePath("secrets/ed25519_public"),
				Private: bytes.String(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: marshaledPrivateKey})),
			},
		)
	})
	require.ErrorIs(t, signerErr, errors.ErrInvalidKeyType)
}
