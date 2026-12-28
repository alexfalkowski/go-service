// Package errors defines errors shared by session drivers.
package errors

import "github.com/alexfalkowski/go-service/v4/errors"

// ErrMissing indicates that a session is absent or expired.
var ErrMissing = errors.New("session: missing")

// ErrNotFound indicates an unknown session driver kind.
var ErrNotFound = errors.New("session: driver not found")

// ErrInvalidURL indicates a missing or malformed Redis URL.
var ErrInvalidURL = errors.New("session: invalid driver url")
