package token

// Kind identifies a token implementation or a transport policy.
type Kind uint8

// Inherit uses the transport's authentication and access policy.
const Inherit Kind = 0

// None skips token verification and access control.
const None Kind = 1

// Opaque requires a registered opaque bearer token and a matching grant.
const Opaque Kind = 2

// JWT requires a JWT bearer token and a matching grant.
const JWT Kind = 3

// Paseto requires a PASETO bearer token and a matching grant.
const Paseto Kind = 4

const (
	jwtName    = "jwt"
	opaqueName = "opaque"
	pasetoName = "paseto"
)

// ParseKind looks up a concrete token kind by its configuration name.
// [Inherit] and [None] are policy choices and have no configuration names.
func ParseKind(name string) (Kind, bool) {
	switch name {
	case jwtName:
		return JWT, true
	case opaqueName:
		return Opaque, true
	case pasetoName:
		return Paseto, true
	default:
		return 0, false
	}
}

// IsTokenRequired reports whether the policy requires an explicit verifier.
// Unknown kinds require verification so a missing verifier denies the request.
func (k Kind) IsTokenRequired() bool {
	switch k {
	case Inherit, None:
		return false
	default:
		return true
	}
}
