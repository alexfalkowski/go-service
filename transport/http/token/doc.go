// Package token authenticates HTTP requests and supplies bearer tokens for outbound calls.
//
// Routes are public by default, even when transport.http.token or transport.access is configured.
// Use [github.com/alexfalkowski/go-service/v4/net/http.WithRouteAuth] to set the credential and permission for a protected route.
// Malformed bearer headers return 400. Missing tokens and verification failures return 401. A verified caller without a Casbin grant for the route receives 403.
//
// Read the verified subject with [github.com/alexfalkowski/go-service/v4/meta.UserID] in your handler.
// For an outbound client, use [github.com/alexfalkowski/go-service/v4/transport/http.WithClientTokenGenerator] with the destination's generator.
package token
