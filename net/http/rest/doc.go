// Package rest provides REST-style HTTP handler registration and client helpers for go-service.
//
// # Server-side routing
//
// Request a *[Server] in your route registration function. For example, server.Get("/reports/{id}", getReport) registers GET /reports/{id}.
// Use [Server.Get] for reads and [Server.Post] for requests with a body.
//
// The server decodes request bodies according to Content-Type, defaulting to JSON when the header is absent.
// Malformed or unsupported request types return HTTP 415. The first Accept media type selects the response format, falling back to Content-Type when Accept is absent.
// The server writes handler errors using [github.com/alexfalkowski/go-service/v4/net/http/status].
//
// [Server.StreamGet] handlers send responses through a [Stream]. [Server.StreamPost],
// [Server.StreamPut] and [Server.StreamPatch] handlers use a [RequestStream] to
// receive requests and send responses over HTTP/2.
//
// # Client helpers
//
// [NewClient] accepts a shared HTTP client and
// [github.com/alexfalkowski/go-service/v4/net/http/content.Content].
// Configure transport, redirect policy and timeout on the HTTP client.
// The caller owns the connection pool and its cleanup.
//
// [Client.StreamGet] passes a [ResponseStream] to the callback. [Client.StreamPost],
// [Client.StreamPut] and [Client.StreamPatch] pass a [RequestResponseStream].
package rest
