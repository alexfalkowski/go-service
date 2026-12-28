// Package auth defines opt-in authentication policies for HTTP routes and gRPC methods.
//
// HTTP routes are public unless they require a kind. A gRPC method uses its
// service policy unless overridden. Without either policy the method is public.
// Configuring a verifier alone never protects an endpoint.
package auth

// Kind selects the credential required before checking the caller's access grant.
// Its zero value is [None].
type Kind uint8

// None makes an endpoint public, skipping authentication and access control.
// On a gRPC method it overrides a service-wide authentication requirement.
const None Kind = 0

// Opaque requires a provisioned opaque bearer token.
const Opaque Kind = 1

// JWT requires a JSON Web Token.
const JWT Kind = 2

// Paseto requires a PASETO bearer token.
const Paseto Kind = 3

// Session requires a browser session on an HTTP route.
const Session Kind = 4
