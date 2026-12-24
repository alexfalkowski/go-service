// Package rpc provides RPC-style HTTP handler registration and client helpers for go-service.
//
// # Server-side routing
//
// Request a *[Server] in your route registration function. For example, server.Route("/greet.v1.Greeter/SayHello", sayHello) registers POST /greet.v1.Greeter/SayHello.
// Use [Server.Route] for unary calls.
//
// The server decodes request bodies according to Content-Type, defaulting to JSON when the header is absent.
// Malformed or unsupported request types return HTTP 415. The first Accept media type selects the response format, falling back to Content-Type when Accept is absent.
// The server writes handler errors using [github.com/alexfalkowski/go-service/v3/net/http/status].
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
