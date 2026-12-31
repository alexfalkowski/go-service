package auth

import "github.com/alexfalkowski/go-service/v4/strings"

// NewPolicy pairs kind with the first permission, if supplied.
// [None] ignores permissions. A missing or blank first permission leaves a
// protected endpoint without a grant, so the transport denies access.
func NewPolicy(kind Kind, permissions ...string) Policy {
	policy := Policy{Kind: kind}
	if kind != None && len(permissions) > 0 && !strings.IsEmpty(strings.TrimSpace(permissions[0])) {
		policy.Permission = permissions[0]
	}
	return policy
}

// Policy specifies the credential and permission required by an endpoint.
// The zero value makes the endpoint public.
type Policy struct {
	// Permission names the grant required after authentication.
	Permission string
	// Kind selects the credential required to authenticate the caller.
	Kind Kind
}
