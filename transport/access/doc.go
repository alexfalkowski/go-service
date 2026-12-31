// Package access checks named permissions using an embedded Casbin RBAC model.
//
// HTTP routes and gRPC methods supply a permission to [Controller.HasAccess].
// The controller checks the verified [github.com/alexfalkowski/go-service/v4/meta.UserID]
// against the policy loaded at startup. A permission can be shared across transports.
//
// A policy can grant permissions directly or through roles. For example,
// both Alice and members of role:operator can read reports with this policy.
//
//	p, role:reader, reports:read
//	g, user:alice, role:reader
//	g, role:operator, role:reader
//
// Keep subject and role names distinct. Casbin's string adapter can skip
// malformed rows, so validate policies before deployment.
package access
