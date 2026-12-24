// Package token authenticates HTTP requests and supplies bearer tokens for outbound calls.
//
// Set transport.http.token.kind to jwt, paseto or opaque. The HTTP server verifies the configured kind by default.
// Use [github.com/alexfalkowski/go-service/v3/net/http.WithRouteAuth] to require a particular kind on a route.
// Malformed bearer headers return 400. Missing tokens and verification failures return 401. A verified caller without a Casbin grant for the route receives 403.
//
// Read the verified subject with [github.com/alexfalkowski/go-service/v3/meta.UserID] in your handler.
// For an outbound client, use [github.com/alexfalkowski/go-service/v3/transport/http.WithClientTokenGenerator] with the destination's generator.
package token
