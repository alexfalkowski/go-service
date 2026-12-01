// Package meta stores the outbound HTTP RPC method and URL template in the request context.
//
// The HTTP client uses these hints to name spans, and the public net/http/meta package
// exposes them to callers and request logging. Sharing the hints here avoids an import
// cycle between the HTTP client and the public metadata middleware.
package meta
