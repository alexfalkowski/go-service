// Package content encodes HTTP requests and decodes responses for REST and RPC callers.
//
// Request a *[Content] in your downstream client constructor. Both standard application bundles provide it.
// Share it and the same *[github.com/alexfalkowski/go-service/v3/net/http.Client] across REST and RPC clients that use the same connection pool and middleware.
// Configure timeouts, redirects and cookies on the HTTP client before sharing it.
//
// [Content.Unary] uses the client's timeout. [Content.Stream] and [Content.RequestStream]
// use the caller's context to bound stream lifetime. [Content.WithMaxResponseSize]
// limits each buffered response or individual streamed value.
//
// Each call uses [Options] to select the request Content-Type and optional Accept
// header. The response Content-Type selects the decoder, falling back to the request
// Content-Type when absent.
//
// # Error handling
//
// Response handling follows these rules:
//   - If the response body exceeds the configured maximum response size, a 413 status error is returned
//     before any response decoding or error-body interpretation.
//   - If the response Content-Type indicates an error payload (text/error), the body is treated as a
//     message and returned as a [github.com/alexfalkowski/go-service/v3/net/http/status] error.
//   - If the status code is in the 4xx/5xx range and the response is not an error media type,
//     a generic status error is returned.
//   - Otherwise, the response body is decoded into Response (if provided).
package content
