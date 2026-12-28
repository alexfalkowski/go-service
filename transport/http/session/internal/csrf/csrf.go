package csrf

import (
	"crypto/subtle"

	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// Required reports whether an authenticated request needs a CSRF proof.
func Required(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

// Verify requires exactly one X-CSRF-Token header matching the session proof.
// Login and logout always require verification, regardless of the HTTP method.
func Verify(header http.Header, proof string) error {
	values := header.Values("X-Csrf-Token")
	if len(values) != 1 || subtle.ConstantTimeCompare(strings.Bytes(values[0]), strings.Bytes(proof)) != 1 {
		return status.SafeError(http.StatusForbidden, nil)
	}
	return nil
}
