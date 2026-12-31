package env

import (
	"cmp"

	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// NewUserID returns the service identity used as the JWT or PASETO subject
// when passed to an HTTP or gRPC client.
//
// A non-empty SERVICE_USER_ID supplies the complete identity. Otherwise,
// the identity is "service:<name>" and is shared by replicas with the same name.
func NewUserID(name Name) UserID {
	return UserID(cmp.Or(os.Getenv("SERVICE_USER_ID"), strings.Concat("service:", name.String())))
}

// UserID is the service user identifier.
type UserID string

// String returns the user id value as a string.
func (id UserID) String() string {
	return string(id)
}
