// Package rpc provides RPC-style HTTP handler registration and client helpers for go-service.
//
// This package is built on top of [github.com/alexfalkowski/go-service/v3/net/http/content/unary].
//
// # Server-side routing
//
// [Server] (constructed via [NewServer], typically via dependency injection) registers POST handlers on
// its configured router using method-qualified patterns of the form:
//
//	"POST <pattern>"
//
// For example, calling server.Route("/greet.v1.Greeter/SayHello", handler) registers the route pattern
// "POST /greet.v1.Greeter/SayHello".
//
// Unary handlers are constructed using [github.com/alexfalkowski/go-service/v3/net/http/content/unary.NewRequestHandler], which:
//   - decodes the request body into a request model from Content-Type, falling back to JSON when
//     Content-Type is absent, and rejecting it with 415 when it is unparseable, unregistered, or
//     intentionally undecodable, and
//   - encodes the response model using the first Accept media type, falling back to Content-Type when
//     Accept is absent.
//
// Errors are written using net/http/status helpers.
//
// [Server.StreamRoute] handlers use a [RequestStream] to receive requests and
// send responses over HTTP/2.
//
// # Client helpers
//
// [NewClient] accepts a shared HTTP client and
// [github.com/alexfalkowski/go-service/v3/net/http/content.Content].
// Configure transport, redirect policy and timeout on the HTTP client.
// The caller owns the connection pool and its cleanup.
package rpc
