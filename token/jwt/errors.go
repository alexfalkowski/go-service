package jwt

import "github.com/golang-jwt/jwt/v5"

// ErrTokenMalformed aliases the upstream malformed JWT error.
var ErrTokenMalformed = jwt.ErrTokenMalformed

// ErrTokenSignatureInvalid aliases the upstream invalid JWT signature error.
var ErrTokenSignatureInvalid = jwt.ErrTokenSignatureInvalid

// ErrTokenUnverifiable indicates that the JWT signing method or verification key could not be resolved.
var ErrTokenUnverifiable = jwt.ErrTokenUnverifiable
