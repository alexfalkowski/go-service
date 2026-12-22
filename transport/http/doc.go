// Package http provides HTTP transport wiring for services built with go-service.
//
// It provides constructors and go-signal module wiring for HTTP servers and HTTP clients with standardized
// concerns such as:
//
//   - content negotiation and request/response encoding ([github.com/alexfalkowski/go-service/v3/net/http/content/unary])
//   - MVC view rendering support ([github.com/alexfalkowski/go-service/v3/net/http/mvc])
//   - RPC and REST routing helpers ([github.com/alexfalkowski/go-service/v3/net/http/rpc], [github.com/alexfalkowski/go-service/v3/net/http/rest])
//   - request metadata extraction and propagation ([github.com/alexfalkowski/go-service/v3/net/http/meta])
//   - token authentication (server-side verification and client-side injection) ([github.com/alexfalkowski/go-service/v3/transport/http/token])
//   - client retries and circuit breakers ([github.com/alexfalkowski/go-service/v3/transport/http/retry], [github.com/alexfalkowski/go-service/v3/transport/http/breaker])
//   - server-side and client-side rate limiting ([github.com/alexfalkowski/go-service/v3/transport/http/limiter])
//   - health endpoints wiring ([github.com/alexfalkowski/go-service/v3/transport/http/health])
//   - Prometheus metrics endpoint wiring ([github.com/alexfalkowski/go-service/v3/transport/http/telemetry/metrics])
//
// Common lower-level HTTP primitives from [github.com/alexfalkowski/go-service/v3/net/http] are also re-exported here so transport consumers can
// stay on a single import path. This package still focuses on higher-level server/client composition,
// middleware policy, and go-signal wiring.
//
// The primary entrypoint for DI consumers is [Module], which composes the HTTP transport stack and
// registers handlers/constructors needed to run an HTTP server. In typical service applications this
// happens through [github.com/alexfalkowski/go-service/v3/module.Server] and `go-service-template`, so most consumers never call lower-level
// registration helpers directly.
//
// # Server wiring
//
// [NewServer] constructs an HTTP server service when enabled via config. When HTTP is disabled in the
// transport config, constructors in this package typically return nil so downstream wiring can treat
// the server as "not enabled".
//
// The server middleware chain typically includes metadata extraction, optional logging, optional token
// verification, and optional rate limiting. Route policy from [RoutePolicy] controls middleware bypasses:
// registered operation routes such as health and metrics do not require auth and do not consume limiter
// capacity by default, while registered unauthenticated routes bypass token verification and access control
// only.
// Non-streaming routes also receive the configured unary request timeout; streaming routes retain their
// stream-specific lifecycle controls.
//
// # Client wiring
//
// [NewClient] constructs an `*http.Client` using the middleware stack described by [NewRoundTripper].
// The stack can include metadata propagation, logging, token injection, retries, circuit breaking, and
// client-side rate limiting, depending on the provided options.
//
// Pass the returned client directly to REST, RPC, CloudEvents and SDK constructors.
// Both standard bundles provide the shared [github.com/alexfalkowski/go-service/v3/net/http/content.Content]
// used by REST and RPC. These adapters reuse the client's transport and instrumentation.
// Use [NewRoundTripper] for consumers that accept only a transport.
//
// Validate configured destinations with [github.com/alexfalkowski/go-service/v3/net/url.ParseSecureURL].
// Apply timeout, TLS, breaker and retry settings explicitly using the corresponding client options.
// To close idle connections at application shutdown, use [WithClientLifecycle] with [NewClient].
// Construct the client before registering consumers so they stop before the pool closes.
//
// # Manual composition note (TLS filesystem)
//
// Use [WithClientFS] to supply filesystem access when constructing a client with
// TLS sources. The filesystem supplied to [Register] is the client fallback and
// is used for servers. These filesystems are used by
// [github.com/alexfalkowski/go-service/v3/config/server.NewConfig] and [github.com/alexfalkowski/go-service/v3/config/client.NewConfig] to resolve TLS "source strings"
// (for example `file:<path>` or `env:VAR`) when materializing the
// runtime `*crypto/tls.Config`.
//
// The standard [github.com/alexfalkowski/go-service/v3/module.Server] and
// [github.com/alexfalkowski/go-service/v3/module.Client] bundles register the filesystem before constructing OpenFeature
// providers. [Module] also registers it for direct HTTP transport composition.
// For manual setup, call [Register] before constructing a TLS server that reads
// file sources or an HTTP client that relies on the fallback filesystem.
package http
