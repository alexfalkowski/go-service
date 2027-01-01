package user

import (
	"github.com/alexfalkowski/go-service/v4/crypto/bcrypt"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// ErrInvalidCredentials is returned for every rejected login.
var ErrInvalidCredentials = errors.New("user: invalid credentials")

// NewVerifier checks passwords against the selected [Provider].
func NewVerifier(users Provider, signer *bcrypt.Signer) *Verifier {
	return &Verifier{users: users, signer: signer}
}

// Verifier checks MVC login credentials against configured accounts.
type Verifier struct {
	signer *bcrypt.Signer
	users  Provider
}

// Verify checks a password and returns "user:<name>" on success.
// Invalid credentials, including empty passwords and passwords over 72 bytes,
// return an empty subject and [ErrInvalidCredentials].
func (v *Verifier) Verify(name, password string) (string, error) {
	if strings.IsEmpty(password) || len(password) > 72 {
		return strings.Empty, ErrInvalidCredentials
	}

	hash := v.users.Get(name)
	if strings.IsEmpty(hash) {
		return strings.Empty, ErrInvalidCredentials
	}
	if err := v.signer.Verify(strings.Bytes(hash), strings.Bytes(password)); err != nil {
		return strings.Empty, ErrInvalidCredentials
	}

	return strings.Concat("user:", name), nil
}
