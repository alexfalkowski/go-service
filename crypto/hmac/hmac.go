package hmac

import (
	"crypto/hmac"
	"crypto/sha512"

	crypto "github.com/alexfalkowski/go-service/v3/crypto/errors"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
)

const (
	// Size is the HMAC-SHA-512 signature size in bytes.
	Size = sha512.Size

	// MinKeySize is the minimum key length in bytes accepted by [NewSigner].
	MinKeySize = 32
)

// NewSigner constructs an HMAC-SHA-512 Signer when configuration is enabled.
//
// Disabled behavior: if cfg is nil (disabled), NewSigner returns (nil, nil).
//
// Enabled behavior: NewSigner resolves the HMAC key material via cfg.GetKey(fs) and returns a Signer
// configured to use HMAC-SHA-512 for signing and verification.
//
// NewSigner returns [crypto.ErrMissingKey] for an empty key and [crypto.ErrInvalidKeySize]
// for a non-empty key shorter than [MinKeySize]. It propagates key source errors.
func NewSigner(fs *os.FS, cfg *Config) (*Signer, error) {
	if !cfg.IsEnabled() {
		return nil, nil
	}
	if strings.IsEmpty(cfg.Key) {
		return nil, crypto.ErrMissingKey
	}

	k, err := cfg.GetKey(fs)
	if err != nil {
		return nil, err
	}
	if len(k) == 0 {
		return nil, crypto.ErrMissingKey
	}
	if len(k) < MinKeySize {
		return nil, crypto.ErrInvalidKeySize
	}

	return &Signer{key: k}, nil
}

// Signer signs and verifies messages using HMAC-SHA-512.
//
// The key is treated as a secret. Do not log it or expose it in errors.
type Signer struct {
	key []byte
}

// Sign computes the HMAC-SHA-512 of msg and returns the resulting MAC.
//
// This method does not fail for a valid signer configuration; it returns a nil error for API
// compatibility with other signers in this module.
func (s *Signer) Sign(msg []byte) ([]byte, error) {
	mac := hmac.New(sha512.New, s.key)
	mac.Write(msg)

	return mac.Sum(nil), nil
}

// Verify checks that sig is a valid HMAC-SHA-512 for msg.
//
// Verification uses [crypto/hmac.Equal] to compare MACs in constant time.
//
// It returns [github.com/alexfalkowski/go-service/v3/crypto/errors.ErrInvalidMatch] when verification fails.
func (s *Signer) Verify(sig, msg []byte) error {
	mac := hmac.New(sha512.New, s.key)
	mac.Write(msg)

	if !hmac.Equal(sig, mac.Sum(nil)) {
		return crypto.ErrInvalidMatch
	}

	return nil
}
