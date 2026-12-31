// Package http provides HTTP servers and clients for go-service.
//
// # Serving requests
//
// Enable transport.http in your service configuration and add a route registration function to your service module with signal.Register.
// [github.com/alexfalkowski/go-service/v4/module.Server] supplies the REST, RPC and MVC servers. For raw handlers, request a *[Router] and call [Router.HandleRoute].
//
// Routes are public by default. Configure bearer verifiers under transport.http.token or browser sessions under transport.http.session.
// Use [github.com/alexfalkowski/go-service/v4/net/http.WithRouteAuth] to set the credential and permission for a protected route.
// Grant that permission under transport.access.policy.
// For browser login and logout, inject a [github.com/alexfalkowski/go-service/v4/transport/http/session.Manager] pointer into your registration function.
// Anonymous routes still consume rate limits. Health and metrics endpoints normally bypass both authentication and rate limiting.
//
// Set transport.http.tls.cert and transport.http.tls.key to serve HTTPS. Add transport.http.tls.ca to require client certificates.
// The transport.http.timeout setting bounds non-streaming requests. Use the stream context and read and write timeouts for long-lived streams.
//
// # Calling another service
//
// Use [NewClient] in your application's client constructor. Choose TLS, timeouts, logging, credentials, retries, circuit breaking and rate limiting for that destination.
// Validate the configured destination with [github.com/alexfalkowski/go-service/v4/net/url.ParseSecureURL] before sending credentials.
//
// Share the client across REST, RPC, CloudEvents and SDK calls that use the same policy. Use [NewRoundTripper] for SDKs that accept only a transport.
// Both standard bundles supply the [github.com/alexfalkowski/go-service/v4/net/http/content.Content] used by REST and RPC and resolve file sources for HTTP client TLS.
// Use [WithClientLifecycle] to close idle connections at shutdown. Construct the client before its consumers so they stop before the pool closes.
package http
