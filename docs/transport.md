# 🌐 Transport

[← Back to README](../README.md)

The transport layer provides higher-level wiring and middleware policy for communication in/out of the service.

At a high level:

- `transport/...` contains the opinionated service transport layer: go-signal wiring, composed HTTP/gRPC server and client stacks, retries, breakers, token middleware, health wiring, and related policy.
- `net/...` contains lower-level protocol helpers and reusable primitives such as `net/http`, `net/grpc`, `net/http/meta`, `net/grpc/meta`, `net/grpc/health`, `net/header`, and `net/server`.

Supported stacks include:

- gRPC (<https://grpc.io/>)
- HTTP REST abstraction (`net/http/rest`) using content negotiation
- HTTP RPC abstraction (`net/http/rpc`) using content negotiation
- HTTP MVC helpers (`net/http/mvc`)
- CloudEvents (<https://github.com/cloudevents/sdk-go>)

Use `transport/http/events.NewReceiver(...).Register(...)` to receive events on a POST route and
`NewSender(httpClient, hook, ...).Send(...)` with `net/http/events.ContextWithTarget(...)` to
send events. The sender uses structured HTTP encoding by default. Configure
`WithSenderEncoding(SenderEncodingBinary)` for outbound integrations that
require binary-mode CloudEvents.

For signed events, configure retries with `net/http/events.ContextWithRetriesConstantBackoff`.
Each SDK attempt keeps the same `Webhook-Id` and signs the payload again.
HTTP retries reuse the original signature, which can expire during backoff.
Leave HTTP retries disabled or use `http.WithClientRetry(cfg, retry.SafeMethods)`
from `transport/http` and `transport/http/retry` to exclude POST requests.

Receiving events requires [webhook configuration](webhooks.md). Handle the
error returned by `Receiver.Register`, which leaves the route unregistered if
the webhook verifier is missing. Registered routes require a valid webhook
signature and structured HTTP encoding. Webhook verification authenticates
these routes, which bypass transport token and access middleware.

Token and access-control configuration is documented separately in [Tokens](tokens.md).

## Sharing an HTTP client

Build one standard `*http.Client` for consumers that share a destination and
the same credentials, middleware and redirect policy. Pass it directly to REST,
RPC, CloudEvents or an SDK. Extracting its `Transport` and passing that to
another instrumented constructor can record each request twice.

Both `module.Server` and `module.Client` provide `*content.Content` from
`net/http/content`. For manual wiring, call `content.NewContent(uc, sc, pool)`
with the unary and streaming registries and a buffer pool. Use
`codecs.WithMaxResponseSize(size)` for a copy with a different response limit.

`rest.Client.Do` and `rpc.Client.Post` use `content.Content.Unary` to buffer and
decode a single response. For a sequence of values, see [HTTP streaming](#http-streaming-ndjson).

To migrate from `NewClientFromConfig`, handle an absent config in your
application, validate its endpoint with `net/url.ParseSecureURL` from go-service,
and pass settings explicitly. For example, given an enabled `cfg`, injected
`codecs`, logger `log` and lifecycle `lc`, this constructor body returns both
clients and an error. Here `http` and `breaker` refer to `transport/http` and `transport/http/breaker`.

```go
endpoint, err := url.ParseSecureURL(cfg.Endpoint)
if err != nil {
    return nil, nil, err
}

conn, err := http.NewClient(
    http.WithClientLifecycle(lc),
    http.WithClientLogger(log),
    http.WithClientTimeout(cfg.Timeout),
    http.WithClientTLS(cfg.TLS),
    http.WithClientBreaker(breaker.NewConfig(cfg.Breaker)),
)
if err != nil {
    return nil, nil, err
}

return rest.NewClient(conn, codecs),
    rpc.NewClient(strings.TrimRight(endpoint.String(), "/"), conn, codecs), nil
```

Pass the request context to both clients so downstream calls contribute to
the [operation summary](telemetry.md#operation-logs). For gRPC clients, pass
`grpc.WithClientLogger(log)` to `transport/grpc.NewClient`.

REST methods take complete URLs. RPC appends the method path to its base URL,
so use a leading slash on the method path in this example. Add retry and token
options when required. The transport client follows same-origin redirects by
default. Use `http.WithClientRedirect` with `net/http.IgnoreRedirect` from
go-service to return all redirects, or pass nil for the standard Go policy
on clients without token injection. Adapters also accept a standard client
built elsewhere and inherit that client's policy. CloudEvents always limits
redirects to the same origin.

Replace the former `net/http/client` wrapper with the shared HTTP client and
content dependencies. Move `WithSenderTimeout` and `WithSenderRoundTripper`
settings to `http.WithClientTimeout` and `http.WithClientRoundTripper` when
constructing the client. Use `http.NewRoundTripper` for integrations that only
accept a transport.

## Custom HTTP transports

Replace calls to go-service's former `http.Transport(cfg)` constructor with
`http.NewTransport(cfg)` to keep using the tuned defaults. Use `http.Transport`
to declare or construct the standard-library transport type. For custom
settings, assign an `http.HTTP2Config` to `HTTP2` or use
`http.ProxyFromEnvironment` or `http.ProxyURL` for `Proxy`.

## HTTP content types

The HTTP REST and RPC helpers decode request bodies from the request `Content-Type`, falling back to JSON when `Content-Type` is absent. An unparseable, unregistered, or intentionally undecodable `Content-Type` is rejected with HTTP 415 rather than falling back to JSON. Response encoding uses the first `Accept` media type when present, falling back to the request `Content-Type` when `Accept` is absent. Client helpers can set `ContentType` for the request body and `Accept` for an independent response format.

Built-in text/object payload media types include:

- `application/json`
- `application/hjson`
- `application/yaml`
- `application/toml`
- `application/octet-stream`, `text/plain`

Internal binary payload media types include:

- `application/vnd.msgpack`
- `application/gob`

Built-in protobuf-oriented media type aliases include:

- `application/proto`, `application/pb`, `application/protobuf`, `application/protobin`, `application/pbbin`
- `application/protojson`, `application/pbjson`
- `application/prototext`, `application/prototxt`, `application/pbtxt`

> [!NOTE]
>
> - `application/hjson` maps to the built-in `hjson` encoder kind.
> - Unknown or invalid media types fall back to JSON selection only for outbound (`Accept`-driven)
>   negotiation. An absent request `Content-Type` still defaults to JSON, but an unknown or invalid one
>   is rejected with HTTP 415 rather than decoded as a different format than the caller declared.
> - `text/error` is reserved for error responses and should not be sent by clients as a request content type.
>
> `application/toml`, `application/vnd.msgpack`, and `application/gob` can be resolved as media types and remain valid
> response codecs, but REST/RPC request-body decoding — for both single-value and streaming
> (NDJSON) requests — rejects them with HTTP 415. This follows the decoder-bounds rule documented in
> `net/http/content/unary`'s package documentation: a codec is admissible for decoding untrusted input only
> when it is both ratio-bounded and depth-bounded, which TOML, msgpack, and gob are not.

## HTTP streaming (NDJSON)

REST and RPC support streaming routes alongside the single-value helpers above, for responses (and,
over HTTP/2, requests) that arrive as a sequence of values instead of one buffered payload:

| single-value                                                                        | streaming                                                                                                   | direction     | HTTP/2 required |
| ----------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- | ------------- | --------------- |
| `rest.Server.Get`/`rest.Server.Route`                                               | `rest.Server.StreamGet`/`rest.Server.StreamRoute`                                                           | send-only     | no              |
| `rest.Server.Post`/`rest.Server.Put`/`rest.Server.Patch`/`rest.Server.RouteRequest` | `rest.Server.StreamPost`/`rest.Server.StreamPut`/`rest.Server.StreamPatch`/`rest.Server.StreamRouteRequest` | bidirectional | yes             |
| `rpc.Server.Route`                                                                  | `rpc.Server.StreamRoute`                                                                                    | bidirectional | yes             |

On the server, a send-only REST handler calls `Send` on a `*rest.Stream[Res]`.
Bidirectional handlers use `*rest.RequestStream[Req, Res]` or `*rpc.RequestStream[Req, Res]`
to receive requests with `Recv` and send responses with `Send`.

On the REST client, a `rest.StreamHandler` receives a `*rest.ResponseStream` for reading
responses. A `rest.RequestStreamHandler` receives a `*rest.RequestResponseStream` for
sending requests and reading responses.
These types alias the shared client types used by `content.Content.Stream` and
`content.Content.RequestStream`.

For a bidirectional POST, given a configured `*rest.Client` named `c`, an
HTTP/2 endpoint `url`, and application-defined `request` and `response` models:

```go
err := c.StreamPost(ctx, url,
    rest.Options{ContentType: media.NDJSON, Accept: media.NDJSON},
    func(_ context.Context, stream *rest.RequestResponseStream) error {
        if err := stream.Send(&request); err != nil {
            return err
        }
        return stream.Recv(&response)
    },
)
```

Import `context` from go-service, and `rest` and `media` from its `net/http`
packages. Handle the returned error before using the response. The configured
client transport must negotiate HTTP/2, including h2c where applicable.

## HTTP route policy

Register a raw HTTP handler with `http.Router.HandleRoute` and compose its policy in the same call:

```go
router.HandleRoute(
	"GET /feed",
	handler,
	http.WithRouteOperation(),
	http.WithRouteUnauthenticated(),
)
```

> [!WARNING]
> `http.WithRouteOperation` is for service-owned infrastructure paths, such as the health and metrics routes.
> Operation matching is path-only, so it marks the pattern's path for **every** method — marking `GET /feed`
> also marks a separately registered `POST /feed` — and supported middleware treats an operation route as
> exempt from token verification, access control, and rate limiting. Operation routes skip server request
> logs, spans, and metrics. `http.WithRouteUnauthenticated` bypasses transport token verification and access control while
> retaining rate limiting and normal outcome logging; use it only when another boundary protects the route.

REST and RPC route helpers accept HTTP route options. Streaming helpers add their inherent stream direction,
and supplied streaming options are additive.

MVC view routes accept `mvc.WithRouteUnauthenticated` and `mvc.WithRouteCacheControl` together or separately.
MVC forwards only the authentication option to the transport route policy.
MVC static helpers keep their `StaticOption` signature; use
`mvc.WithStaticUnauthenticated()` to opt a static route out of authentication.

> [!IMPORTANT]
> Route policy registration now happens only through `HandleRoute`. This intentionally removes the previous
> `Router.Handle*` and mutating `RoutePolicy` registration APIs from v2. Migrate `Router.Handle` to `HandleRoute`
> without options, and migrate specialized registration to `HandleRoute` with the corresponding `WithRoute*` option.
> Replace `IsStreaming` checks with the separate `IsRequestStreaming` and `IsResponseStreaming` checks.

> [!IMPORTANT]
> Single-value helpers live in `github.com/alexfalkowski/go-service/v3/net/http/content/unary`; streaming helpers
> live in `github.com/alexfalkowski/go-service/v3/net/http/content/stream`. Import `unary` for `Content`, `Media`,
> `NewContent`, `NewHandler`, and `NewRequestHandler`; import `stream` for incremental request/response helpers.
> `stream.NewHandler` and `stream.NewRequestHandler` take `*stream.Content`, while unary handlers take
> `*unary.Content`. `rest.NewServer`, `rpc.NewServer`, and `content.NewContent` take the unary and streaming content
> owners separately.
> Migrate root `content` imports and identifiers to `content/unary` and `unary`, respectively; use
> `net/http.ContentTypeKey` and `net/http.AcceptKey` for the shared header names.

The initial wire format is NDJSON (`application/x-ndjson`), newline-delimited JSON values, resolved
through a separate streaming encoder/decoder registry (`encoding/stream.Map`) from the single-value one
above — an unregistered or unparseable streaming media type is rejected outright rather than falling
back to JSON, unlike single-value negotiation.

> [!NOTE]
>
> - Bidirectional streaming routes require HTTP/2 (including h2c); a request over HTTP/1.x is rejected
>   with `505 HTTP Version Not Supported` before the handler runs. Send-only streaming routes have no
>   such requirement and stay fully supported on HTTP/1.1 chunked responses.
> - A `HEAD` request to a send-only streaming route (matched by the same mux pattern as `GET`) gets the
>   negotiated response headers with an implicit 200; the stream handler itself is never invoked.
> - Streaming responses are not gzip-compressed, regardless of the client's `Accept-Encoding`.
> - `max_receive_size` applies per decoded value on a streaming request body, not as a cumulative total
>   across the whole stream; overall stream volume is controlled by the configured rate limiter instead,
>   which charges one token per streamed message in addition to the token charged when the stream opens.
> - A successful `Send` extends the HTTP server's configured write timeout, and on a bidirectional
>   stream a successful `Recv` extends both the read and write timeouts (and `Send` extends both too),
>   so a slow-but-active stream is not severed by a whole-stream deadline in either direction; bound a
>   client-side streaming call with the request context instead of the client's overall request timeout.
> - The per-message read/write timeouts follow the same `options.read_timeout`/`options.write_timeout`
>   precedence as the server's own timeouts (see [Transport configuration (servers)](#transport-configuration-servers)),
>   falling back to `30s` when the corresponding option is unset.
> - Streaming requests are never retried by the client's retry middleware.
> - A stream failure after the response has committed is recorded as a trace error and in the access log, then
>   aborts the response so clients do not receive a clean but truncated stream. The upstream HTTP server RED
>   metrics do not record aborted streams; use the access log to investigate that failure class.
> - During standard server shutdown, stream handler contexts are canceled. Handlers must return after
>   `ctx.Done()` when waiting on an upstream source; an active `Recv` ends with the drain signal. A blocked
>   `Send` remains subject to the configured write timeout. If the lifecycle shutdown deadline expires, the
>   server force-closes remaining HTTP connections, so clients observe a transport error. A bidirectional
>   HTTP/2 client may observe the forced request-body close as a stream reset and should reconnect to a
>   non-draining server.

## HTTP route misses

The HTTP transport uses `net/http.NewMuxErrorHandler` to offer generated
404 and 405 responses to [MVC status views](#http-status-views). Matched
routes keep control of their responses.

When token verification or access control is enabled, the mux resolves the
request before either check. An unknown path returns 404. For a protected
RPC registered as `POST /hello`, a `GET /hello` returns 405 with `Allow: POST`,
while a `POST /hello` without a valid token returns 401. A matching wildcard
or catch-all route follows its registered policy.

Route misses skip token verification, access control and application
middleware (`ServerParams.Handlers`) so a rewrite cannot send an unchecked
request to a protected handler. On a match, clearing the request pattern
in one handler does not skip later middleware. Misses use the unary timeout
and request body limit, even when the decoded path resembles a streaming
route. Metadata parsing and [rate limits](limiter.md#per-path-quotas) can
also reject the request before the mux responds.

- Register `server.Error(http.StatusNotFound, controller)` for a missing
  route. The transport uses `status.WriteError` and its usual `text/error`
  fallback.
- Register `server.Error(http.StatusMethodNotAllowed, controller)` for a
  known path requested with an unsupported method. The response keeps
  HTTP 405 and the mux's `Allow` header. The controller can read the allowed
  methods with `meta.Response(ctx).Header().Get("Allow")`. API clients,
  applications without a 405 view and failed renders keep the mux's original
  plain-text response.

### Migrating a custom mux

The standard transport already handles route misses. If you wrap a mux
yourself, replace `http.NewNotFoundHandler(mux, pool, status.NotFoundHandler())`
with the following call using the framework's `net/http` and `net/http/status`
packages.

```go
handler := http.NewMuxErrorHandler(mux, pool, status.HandleMuxError)
```

If you supplied a chain of `http.NotFoundHandler` callbacks, combine them
into one `func(http.ResponseWriter, *http.Request, int) bool` and pass it
in place of `status.HandleMuxError`. The last argument is the status code.
The mux headers are already set. Return true after writing a replacement,
or false without writing to keep the mux response. For 404-only handling,
return false for 405 to preserve the original body and `Allow` header.
For MVC pages, see
[Migrating a 404 controller](#migrating-a-404-controller).

## HTTP request logs

Server requests and standalone client calls produce their own [operation summaries](telemetry.md#operation-logs).
Client calls inside a request or job contribute `http.calls` and `http.duration` to the parent summary.
Transport errors and responses with status 400 or above also increment `http.errors`.

Server and standalone client records include the lowercase HTTP verb in `http.request.method` and the path in `url.path`.
Ordinary HTTP request messages also use the lowercase verb. On the server, the outcome message uses the matched
`http.route` when available, for example `http: get /repos/{owner}/{repo}`.
For a standalone client call, the message includes the destination and request path, for example
`http: get api.github.com/repos/alexfalkowski/abgleich`. The `server.address` field holds the
destination hostname. Use `net/http/meta.WithURLTemplate(ctx, "/repos/{owner}/{repo}")` with
the context of a single outbound call to add `url.template` and use it in the client message.
The `url.path` field still carries the request path. Redirects use their own destination and path.

The HTTP RPC helpers identify calls with service-prefixed RPC paths automatically. For example,
`POST /greet.v1.Greeter/SayHello` logs as `http: greet.v1.Greeter/SayHello` with
`service=greet.v1.Greeter` and `method=SayHello`. Custom registrations and clients can use
`net/http.WithRouteRPC()` and `net/http/meta.WithRPCMethod(ctx, "/greet.v1.Greeter/SayHello")`.
On outbound RPC calls, an explicit RPC method takes precedence over a URL template.
The client infers the method from the path only when neither hint is supplied.
For REST and MVC log filters that previously used `service` and `method`, use `http.request.method`
with `http.route` on the server or with `server.address` and `url.template` or `url.path` on the client.

## HTTP MVC with HTMX

Serve a full page at a URL that works for direct navigation and ordinary form
submissions. For a read-only fragment, register a GET route and target it with
`hx-get`. With HTMX loaded in the full layout, this form swaps the results in
place. A regular submission loads the full page.

```html
<form action="/search" method="get" hx-get="/search/results"
      hx-target="#results" hx-swap="outerHTML">
  <label for="query">Search</label>
  <input id="query" name="q" type="search">
  <button type="submit">Search</button>
</form>
```

Create the paired views at route registration. Here `search(view)` binds the
controller to a view and the results template renders an element with
`id="results"` in both layouts.

```go
full, partial := server.NewViewPair("search.tmpl")
cache := mvc.WithRouteCacheControl("no-store")
server.Get("/search", mvc.Action[SearchPage]{Handle: search(full)}, cache)
server.Get("/search/results", mvc.Action[SearchPage]{Handle: search(partial)}, cache)
```

`WithRouteCacheControl` sets `Cache-Control` before the controller runs,
including when the action later renders an error. An omitted option or empty
value leaves the header alone. Set a different value in the controller or
failure handler if the response needs it. Use `WithStaticCacheControl` for
static routes.

For MVC routes that use GET for full pages and PUT for fragments, a controller
can use `partial := mvc.IsPut(ctx)`.

Use `http.IsHTMX(meta.Request(ctx))` to check `HX-Request: true`. To push a
server-selected URL after a successful fragment response, set
`http.HXPushURLKey` on `meta.Response(ctx).Header()`. The pushed URL should
serve a full page when opened directly. [HTMX history](https://four.htmx.org/reference/attributes/hx-push-url/)

For a single URL that serves both views, HTMX 4 sends `HX-Request-Type: partial`
for targeted swaps. Serve the full view for ordinary requests and history
restoration. Add `Vary: HX-Request-Type` to both variants when that header
selects the view, and include any additional request headers used to make the
selection. [HTMX request types](https://four.htmx.org/reference/headers/HX-Request-Type/) · [HTMX caching](https://four.htmx.org/docs/#caching)

## HTTP MVC errors

Pass an `mvc.Action` to `Route`, `Get`, `Post`, `Put`, `Patch`, or `Delete`.
Put the controller function in `Handle`. It can return a view and model
alongside an error so `OnFailure` can reuse them. For an `mvc.Action[M]`, the
failure handler receives `mvc.Failure[M]` and returns a view and a client-safe
`*mvc.Error[M]`. MVC sends `Error.Code` as the HTTP status and lets the
template display `.Error.Code` and `.Error.Message` alongside its page model.
`.Error` is nil on success.

```go
server.Get("/search", mvc.Action[SearchPage]{
	Handle: search,
	OnFailure: func(_ context.Context, failure mvc.Failure[SearchPage]) (*mvc.View, *mvc.Error[SearchPage]) {
		if errors.Is(failure.Err, context.DeadlineExceeded) && failure.View != nil && failure.Model != nil {
			failure.Model.Results = nil
			return failure.View, &mvc.Error[SearchPage]{
				Code:    http.StatusServiceUnavailable,
				Message: "The search timed out. Try again.",
				Model:   failure.Model,
			}
		}
		return nil, nil
	},
})
```

Here `search` binds the query to `SearchPage` before fetching results and
returns `(*mvc.View, *SearchPage, error)`. The timeout response renders the
selected query with no results and sends HTTP 503. In the view, render the
message inside `{{ with .Error }}` so it appears only on a failure response.

For a standard error view, leave `Error.Model` nil. MVC then passes the
`*mvc.Error[M]` itself as `.Model`, so the template can read `.Model.Code` and
`.Model.Message`.

`OnFailure` can select different views for different errors and set response
headers through `net/http/meta`. If the handler is omitted or returns a nil view
or error response, MVC tries the [registered status view](#http-status-views)
for the mapped code. Without a matching view, it sends that status with an empty body.
MVC clears the controller's `Content-Length` before invoking `OnFailure` and
clears any pending length when sending an empty error response.

MVC checks the request context at render entry. A request deadline takes
precedence over a successful result or an unrelated controller error. An error
handler can render its selected view with the original request metadata and
language preferences. A canceled request receives an empty 499. If you set
`options.write_timeout`, allow enough time for the controller to finish and the
page to reach the client.

To migrate from `OnError`, use `OnFailure` and replace the `err` parameter
with `mvc.Failure[M]`. Read the error from `failure.Err`. Replace references
to `mvc.ErrorHandler[M]` with `mvc.FailureHandler[M]`. Templates that used
`mvcModelError` for action failures should display `.Error.Message`. MVC
records raw errors in request diagnostics.

### HTTP status views

Register a controller on the application's `*mvc.Server` during route setup.
The standard HTTP transport installs the hook before middleware runs. For
example, the limiter can send a localized 429 even when the route controller
never runs. The application owns the templates, translations and choice of
layout. Provide a [catalog](#http-mvc-localization) with a `slow_down` key,
such as `slow_down: Please wait` in `active.en.yaml` and
`slow_down: Bitte warten` in `active.de.yaml`.

```go
// RateLimitPage is empty because the template uses only the status and localizer.
type RateLimitPage struct{}

full, partial := server.NewViewPair("errors/limit.tmpl")
server.Error(http.StatusTooManyRequests, func(ctx context.Context) (*mvc.View, *RateLimitPage) {
	meta.Response(ctx).Header().Set(http.CacheControlKey, "no-store")
	model := &RateLimitPage{}
	if http.IsHTMX(meta.Request(ctx)) {
		return partial, model
	}
	return full, model
})
```

Here `http`, `meta` and `mvc` refer to the framework's `net/http`,
`net/http/meta` and `net/http/mvc` packages. Both layouts can render the
same block from `errors/limit.tmpl`.

```gotemplate
{{ define "content" }}
  <p role="alert">{{ .Error.Code }} {{ .Localizer.Text "slow_down" }}</p>
{{ end }}
```

For sites that use PUT for in-page updates, select the fragment with
`mvc.IsPut(ctx)`. Add fields to `RateLimitPage` if the layout needs site
metadata. The controller can set headers and should leave all writes to MVC.
Middleware rejections use the context available at the point of rejection.
For example, a language override installed after the limiter cannot affect a
429. The request's `Accept-Language` still applies. If middleware rejects a request
before body validation, the error controller can read the URL and headers
through `meta.Request(ctx)`. Its body is empty.

- `Server.Error` accepts codes 400 through 599. The last registration for a
  code wins. An action's `OnFailure` has priority. Canceled actions retain
  their empty 499 response.
- Requests must list `text/html` as a media type in an `Accept` header or send
  `HX-Request: true`. Responses for registered codes vary on both headers.
  Other clients and unregistered codes keep the usual response from the mux,
  `status.WriteError` or the action.
- MVC preserves the status and headers such as `Retry-After`, `RateLimit` and
  `RateLimit-Policy`. The template sees the status, a safe default
  `.Error.Message` and the application model. The original cause stays in
  request diagnostics. A missing view or template failure leaves the original
  fallback available without sending a partial page. A failed localized view
  keeps `Vary: Accept-Language` on the fallback.
- MVC handles [mux-generated errors](#http-route-misses) and calls to
  `status.WriteError` before the response is committed. If the request ends
  before MVC commits a mux error view, cancellation produces an empty 499
  and an expired deadline produces an empty 504.
- Successful responses and direct `WriteHeader` calls pass through unchanged.
  For a custom HTTP stack, use `server.NewHandler(mux)` for route misses and
  wrap middleware with `server.ErrorHandler(next)` for errors it writes.

#### Migrating a 404 controller

Replace `server.NotFound(controller)` with
`server.Error(http.StatusNotFound, controller)` and change any explicit
`mvc.NotFoundController[M]` types to `mvc.ErrorController[M]`. The controller
signature stays the same. The registration now covers unmatched routes,
404s from `status.WriteError` and unhandled MVC action failures mapped to 404.
Use `.Error.Code` and `.Error.Message` in templates that previously read
`.Meta.mvcModelError`. For a custom mux, `server.NewHandler(mux)` handles
route misses and status errors in place of `server.NotFoundHandler()`.

## HTTP MVC assets

Declare assets with `mvc.NewAssets`. Use the same embedded `io.FS` that
provides the MVC views. Each asset has a name used in templates and exactly one
source. Set `File` to serve a file as-is, `Manifest` to assemble a text template
at startup, or `EntryPoint` to bundle JavaScript at startup.

```go
// NewAssets loads and fingerprints the embedded Logs assets at startup.
func NewAssets(fsys io.FS) (*mvc.Assets, error) {
    assets := []mvc.Asset{
        {Name: "logs.css", File: "static/logs.css"},
        {Name: "error.css", Manifest: "styles/error.tmpl"},
        {Name: "site.js", EntryPoint: "assets/scripts/site.js"},
    }

    return mvc.NewAssets(fsys, "/assets", assets, mvc.WithStaticUnauthenticated())
}
```

Use `assets/scripts/site.js` as the conventional main JavaScript entry point.
Declare the filesystem path explicitly. MVC uses that path independently of
`env.Name`, `SERVICE_NAME`, and the executable name. Use `//go:embed` to include
the entry point and its modules. Load the resulting in-memory IIFE bundle with
a regular `<script>` tag. Each input is an ES module, and the classic script
runs in strict mode. Static imports and literal dynamic imports such as
`import("./labels.js")` resolve relative to the importing file within the
supplied filesystem. Module paths that require a runtime lookup, import attributes,
and legacy import assertions fail startup.
Using `import.meta` also fails startup because classic scripts have no module URL.
For additional bundles, add one asset per entry point with a distinct `Name`.
CSS-only apps can declare just their stylesheets.

If your app uses positional `mvc.Asset` literals, switch to keyed fields when
upgrading. For example, replace `mvc.Asset{"logs.css", "static/logs.css", ""}`
with `mvc.Asset{Name: "logs.css", File: "static/logs.css"}`.

In the app's go-signal module, add `signal.Constructor(NewAssets)`. MVC mounts
the asset routes at startup when a filesystem and a valid layout are configured.
Direct callers pass the assets through `mvc.ServerParams.Assets` and supply an
initialized `mvc.ServerParams.FunctionMap` to `mvc.NewServer`.
Asset routes follow the app's configured token authentication and access
policy by default. Pass `mvc.WithStaticUnauthenticated()` for public assets.
Pass `mvc.WithStaticAuthenticated()` after an unauthenticated option to restore
the app's policy. Serve separate static files with `server.StaticFile`.

During the first rolling deployment from `server.StaticFile` to `mvc.NewAssets`,
a legacy replica can serve cacheable old bytes under a new fingerprint. Choose
a rollout sequence before publishing new asset URLs.

- **Keep the existing prefix.** Replace the manual routes with `mvc.NewAssets`
  on each replica. Keep the asset bytes and the URLs rendered by templates stable
  until every replica serving the prefix validates fingerprints. Then publish
  the new asset versions.
- **Use a new prefix.** Choose a prefix outside all legacy static routes,
  including wildcard routes. Mount the new prefix on every replica while
  templates continue to render the old URLs. Switch templates to the new prefix
  once every replica serves it. Keep the old routes available for pages that
  still reference them.

If the MVC-provided `assetURL` would change the URLs during the first stage,
keep templates on literal legacy URLs or a separately named legacy helper.
Remove the app's legacy `assetURL` decorator when templates switch to using
the MVC-provided helper.

A JavaScript or CSS manifest is a Go text template. Its `include` function inserts
the file's raw contents at that position. Include paths are relative to the root
of the embedded filesystem. The manifest controls script order and CSS cascade
order. Embed the manifest and its fragments in the app's filesystem.
The ordinary Go build includes them through `//go:embed`.

```gotemplate
{{include "scripts/time.js"}}
{{include "scripts/logs.js"}}
```

The layout can reference the assets by name.

```gotemplate
<link rel="stylesheet" href="{{assetURL "logs.css"}}">
<script defer src="{{assetURL "site.js"}}"></script>
```

Each URL has the form `/assets/site.js?v=<sha256>`. MVC hashes the final bytes
during construction and serves those bytes from memory. Requests without `v`
serve the current asset. If supplied, `v` must appear once and match the served
bytes. A malformed query or version mismatch returns `404` with
`Cache-Control: no-store`. Pass `mvc.WithStaticCacheControl` to `mvc.NewAssets` to set
the cache header for successful responses.

A missing file, manifest error, or JavaScript build error fails construction
with the asset name. An unknown name passed to `assetURL` fails view rendering.

### Inline CSS for error pages

When a rate limiter returns `429 Too Many Requests`, it can also reject a
stylesheet request. Give the error view a small, self-contained bundle. For
example, the `styles/error.tmpl` manifest declared above can reuse two files.

```gotemplate
{{include "styles/base.css"}}
{{include "styles/error.css"}}
```

If the layout uses `{{block "site-assets" .}}…{{end}}` for its usual stylesheet
link, override that block in the error view. Keep CSS files out of `mvc.NewLayout`.

```gotemplate
{{define "site-assets"}}
  <style>{{inlineCSS "error.css"}}</style>
{{end}}
```

`inlineCSS` returns the same CSS bytes that MVC prepares and fingerprints at
startup. Rendering looks up the registered name in memory. The asset URL,
cache headers, and rate limits stay the same. Avoid `@import` and external
`url(...)` references if the page must work without additional requests.

Use only trusted, application-owned CSS. MVC inserts the content as
`html/template.CSS` without sanitizing it. The name must identify a registered
`.css` asset declared with `File` or `Manifest`. Unknown names, other asset types,
JavaScript entry points, and content containing `</style` in any letter case
fail view rendering.

## HTTP MVC localization

MVC supports application-owned translation catalogs through `i18n.NewCatalog`.
See [Localization (i18n)](i18n.md) for message files, standalone worker and CLI
use, catalog construction, and go-signal wiring.

In a service composed with `module.Server`, provide a `*i18n.Catalog` from the
service's own go-signal module alongside the existing `io.FS` and `*mvc.Layout` providers.
`io.FS` aliases the standard `io/fs.FS`, so embedded filesystems and existing
providers remain compatible. Direct callers pass the catalog through
`mvc.ServerParams.Catalog`. No top-level configuration block is required.

Templates receive `.Localizer` alongside `.Model` and `.Meta`:

```gotemplate
<html lang="{{ .Localizer.Tag }}">
<h1>{{ .Localizer.Text "page_title" }}</h1>
<p>{{ .Localizer.Message "greeting" .Model }}</p>
<p>{{ .Localizer.Plural "tasks" .Model.Count nil }}</p>
```

`Message` receives the model for named variables. `Plural` selects the language's
CLDR plural form; with nil data its count is available as `.PluralCount`.
Pass a model instead of nil when a pluralized message needs additional variables.
Translations are plain text and retain `html/template` escaping; keep HTML markup
in the view. Missing translations use the default-language message. Missing keys,
missing map variables, invalid plural counts, and execution errors fail rendering
without committing a partial response body.

Each render selects a supported language from an explicit
`mvc.WithLanguage(ctx, preference)`, then the request's `Accept-Language`, then
the catalog default. Install the derived context in middleware before the MVC
handler runs, or pass it directly to `View.Render`. The application owns URL,
cookie, and user-profile preferences; MVC does not read them automatically.
Invalid preferences are ignored. Full, partial, controller-error, and not-found
views all receive the localizer.

Localized renders add `Vary: Accept-Language` and set `Content-Language` to the
selected catalog language; individual missing translations may still use the
default language. Add an appropriate cache policy, such as `Cache-Control: private`,
when selection depends on user-specific preferences. Applications without a
catalog retain existing behavior and have a nil `.Localizer`.

Load catalogs once during startup; there is no runtime mutation or hot reload.
Applications maintain the source catalog for keys used in templates:
`goi18n extract` scans Go message definitions and does not extract HTML template
keys. Localization does not choose timezones, currencies, or date formats.

## Transport configuration (servers)

Transport config root is `transport.Config`:

- `transport.http` and `transport.grpc` embed `config/server.Config` and own their unary `timeout` fields.

Minimal example:

```yaml
transport:
  http:
    address: tcp://localhost:8000
    timeout: 10s
  grpc:
    address: tcp://localhost:9000
    timeout: 10s
```

> [!NOTE]
>
> - Address may use `<network>://<address>` (for example `tcp://:8000`) or a raw listen address such as `:8000`, which defaults to the `tcp` network.
> - If address is omitted, defaults are `tcp://:8080` (HTTP) and `tcp://:9090` (gRPC).
> - A `transport.http` or `transport.grpc` block enables that transport even when only `timeout` is set; omit the block entirely to disable it.
> - `transport.http.timeout` bounds non-streaming handler contexts and `transport.grpc.timeout` bounds unary RPC handlers. Both default to `30s` and do not cap stream lifetime; long-lived HTTP and gRPC streams remain governed by client cancellation and their stream-specific controls.
> - During gRPC shutdown, `GracefulStop` waits for active handlers but does not cancel a stream handler context or interrupt an in-progress `Recv`. Stream handlers that must finish within the lifecycle stop deadline need a bounded or application-owned cancellation workflow; otherwise the lifecycle force-stops the server at that deadline and clients observe a transport error.
> - HTTP socket deadlines and streaming read/write inactivity budgets are controlled by `transport.http.options.read_timeout`, `write_timeout`, `idle_timeout`, and `read_header_timeout`. The initial socket timeouts and streaming inactivity budgets each default to `30s`. For non-streaming requests with no explicit `write_timeout`, the transport sets the socket write deadline to `30s` after the request context deadline. An explicit `write_timeout` sets the whole-response socket limit, and `0s` disables it. gRPC connection and keepalive lifetimes are controlled by `transport.grpc.options` and retain their documented lower-level defaults when unset.
> - For gRPC keepalives, `keepalive_ping_time` is the interval between heartbeats and `keepalive_ping_timeout` is the maximum wait for a heartbeat acknowledgement.
> - gRPC limits each client connection to 64 concurrent streams by default. Set `transport.grpc.options.max_concurrent_streams` to a positive base-10 integer to override it, or to `"0"` to explicitly retain upstream's unbounded behavior.
> - HTTP/2 tuning is opt-in through `transport.http.options`: `http2_max_concurrent_streams` is a base-10 `uint32` count (with `"0"` retaining the Go default), while `http2_max_receive_buffer_per_connection` and `http2_max_receive_buffer_per_stream` are size strings. The connection buffer must be at least `65535B`; the stream buffer must be at least `1B`. Both are capped at `math.MaxInt32` (`2147483647B`). Zero or out-of-range buffer values fall back to Go's HTTP/2 default of `1048576B` (1MB).
> - `max_receive_size` limits inbound payload size. A zero value uses the default `4MB`.
> - For HTTP, `max_receive_size` applies per request body, except for bidirectional streaming routes (see [HTTP streaming (NDJSON)](#http-streaming-ndjson)), where it applies per decoded value instead, with no cumulative total. For gRPC, it applies per inbound unary request and per inbound stream message.
> - MVC does not enforce its own body-size caps; supported HTTP server wiring applies `max_receive_size` before MVC handlers run, and go-service HTTP clients apply their configured response-size cap when reading responses.

Receive-limit example:

```yaml
transport:
  http:
    max_receive_size: 2MB
  grpc:
    max_receive_size: 3MB
```

With low-level server options:

```yaml
transport:
  http:
    address: tcp://localhost:8000
    timeout: 10s
    options:
      read_timeout: 10s
      write_timeout: 10s
      idle_timeout: 10s
      read_header_timeout: 10s
      http2_max_concurrent_streams: "128"
      http2_max_receive_buffer_per_connection: 1MB
      http2_max_receive_buffer_per_stream: 512KB
  grpc:
    address: tcp://localhost:9000
    timeout: 10s
    options:
      keepalive_enforcement_policy_ping_min_time: 10s
      keepalive_max_connection_idle: 10s
      keepalive_max_connection_age: 10s
      keepalive_max_connection_age_grace: 10s
      keepalive_ping_time: 10s
      keepalive_ping_timeout: 10s
```

## TLS for transports

TLS config uses `crypto/tls/config.Config` and fields are source strings:

```yaml
transport:
  http:
    tls:
      cert: file:test/certs/cert.pem
      key: file:test/certs/key.pem
      ca: file:test/certs/rootCA.pem
  grpc:
    tls:
      cert: file:test/certs/cert.pem
      key: file:test/certs/key.pem
      ca: file:test/certs/rootCA.pem
```

Set `ca` on server TLS config to require and verify client certificates for mTLS. Set `ca` on client TLS
config to verify server certificates issued by the same local or private CA. `server_name` is only needed
on clients when the dial address differs from the certificate DNS name.

Server-side TLS requires a complete `cert` and `key` pair whenever TLS material is configured. `ca` enables
client-certificate verification for mTLS, but a CA-only server TLS config fails startup.

Runtime servers require TLS 1.3 or newer on inbound handshakes; clients keep a TLS 1.2 floor so outbound
calls stay interoperable with TLS-1.2-only endpoints.

gRPC clients use insecure transport credentials when TLS is not configured. That default is intended for
local or platform-secured traffic; configure client TLS for calls outside that trusted boundary.

> [!IMPORTANT]
> If you are using `go-service-template` or composing server transport bundles such as `module.Server` or `transport.Module`, the required transport registration is handled for you by DI.
>
> `module.Client` registers the filesystem for outbound HTTP client TLS. To construct an HTTP client before registration, pass `http.WithClientFS(fs)` to `http.NewClient` from `transport/http`. The supplied filesystem resolves TLS sources such as `file:` when constructing the default client transport.
>
> With manual transport wiring, call `transport/http.Register(...)` for HTTP server TLS and for clients that rely on the fallback filesystem. Call `transport/grpc.Register(...)` for gRPC TLS when the transport module does not handle registration.
>
> If you are wiring server lifecycle manually, use `net/server.Register(...)`.

## Forwarded IPs and reflection

> [!WARNING]
> HTTP and gRPC metadata extraction intentionally trusts common forwarded IP headers/metadata such as `X-Forwarded-For`, `X-Real-IP`, `CF-Connecting-IP`, and `True-Client-IP`. Services that rely on extracted IPs for logging, policy, or rate limiting should only receive traffic through trusted edge infrastructure that strips or overwrites client-supplied forwarding headers.

> [!WARNING]
> gRPC server reflection is intentionally always registered by `net/grpc.NewServer` so internal tooling can discover services. Services that should not expose reflection publicly should restrict access with bind addresses, TLS/client authentication, ingress policy, firewall rules, or service-mesh authorization.

## Dependencies

![Dependencies](../assets/transport.png)

## Circuit breakers (client-side)

The transport client wrappers include optional circuit breakers:

- HTTP breaker (`transport/http/breaker`):
  - Scope is per `"<METHOD> <HOST>"`.
  - Default failure statuses are `>=500` and `429`.
  - Requests with an already deadline-exceeded context bypass breaker accounting.
  - Transport errors are counted as failures.
  - Failure status responses are still returned to callers (while breaker accounting records a failure).

- gRPC breaker (`transport/grpc/breaker`):
  - Scope is per `fullMethod`.
  - Default failure codes are `Unavailable`, `DeadlineExceeded`, `ResourceExhausted`, and `Internal`.
  - Errors with other gRPC codes are treated as successful for breaker accounting.

Client config uses the shared `transport/breaker.Config` shape for breaker mechanics. Any config type that
embeds `config/client.Config` has its own `breaker` block under that client config. This example uses
`feature.Config` only because it is one such client config:

```yaml
feature:
  endpoint: localhost:9000
  breaker:
    max_requests: 2
    interval: 15s
    timeout: 5s
    consecutive_failures: 4
```

When manually constructing HTTP or gRPC clients, pass a transport-specific breaker config to
`transport/http.WithClientBreaker(...)` or `transport/grpc.WithClientBreaker(...)`. These configs
embed the shared breaker mechanics and add protocol-specific failure classification:

```go
httpBreaker := httpbreaker.NewConfig(sharedBreaker, 429, 502, 503)
grpcBreaker := grpcbreaker.NewConfig(sharedBreaker, codes.Unavailable, codes.ResourceExhausted)
```

`NewConfig` returns `nil` when the shared breaker config is `nil`, preserving client-option wiring that
disables breakers by omitting breaker config.

`max_requests` controls half-open probe concurrency. `interval` controls the
closed-state count reset window. `timeout` controls how long the breaker stays
open before allowing half-open probes. `consecutive_failures` controls when the
breaker opens. Zero values keep the package defaults.

Instead of (or alongside) `consecutive_failures`, `failure_ratio` and
`min_requests` open the breaker on a sustained error rate rather than an
unbroken run of failures:

```yaml
feature:
  endpoint: localhost:9000
  breaker:
    failure_ratio: 0.5
    min_requests: 10
```

`failure_ratio` is the fraction of failed requests (0 < r <= 1) within the
current `interval` that opens the breaker, evaluated only once `min_requests`
requests have been observed. When `failure_ratio` is set, it takes precedence
over `consecutive_failures`.

HTTP `StatusCodes` and gRPC `Codes` are optional replacement lists for failure
classification. When omitted, the default lists above apply. When set, only the
configured values count as breaker failures, so include the defaults as well
when extending rather than replacing default behavior.

## Client retries

Client config uses the shared `transport/retry.Config` shape for retry mechanics. Any config type that embeds
`config/client.Config` has its own `retry` block under that client config. This example uses `feature.Config`
only because it is one such client config:

```yaml
feature:
  endpoint: localhost:9000
  retry:
    timeout: 1s
    backoff: 100ms
    attempts: 3
    strategy: exponential
```

When manually constructing HTTP or gRPC clients, pass a transport-specific retry config to
`transport/http.WithClientRetry(...)` or `transport/grpc.WithClientRetry(...)`. These configs embed the
shared retry mechanics and add protocol-specific failure classification:

```go
httpRetry := httpretry.NewConfig(sharedRetry, 429, 502, 503)
grpcRetry := grpcretry.NewConfig(sharedRetry, codes.Unavailable, codes.ResourceExhausted)
```

`NewConfig` returns `nil` when the shared retry config is `nil`, preserving client-option wiring that
disables retries by omitting retry config.

`attempts` is the total number of attempts, including the initial call. A value
of `0` or `1` means no retry beyond the first attempt; values above `10` are
rejected during config validation. `backoff` is the base delay between retry
attempts.

The `constant` strategy reuses the base delay for every wait. The `exponential`
strategy starts at the base delay and doubles it on each retry. The `fibonacci`
strategy uses base multiples of 1, 1, 2, 3, 5, and so on. An unset `strategy`
uses `constant`. All strategies apply jitter, and config validation rejects
unsupported values.

`timeout` is transport-specific. gRPC unary retries apply it per attempt, so
total elapsed time can include multiple attempt timeouts plus backoff unless the
caller context ends first. HTTP retries do not create a retry-owned per-attempt
timeout; bound outbound HTTP calls with the request context or
`http.Client.Timeout`.

`max_backoff` caps the per-attempt backoff duration before jitter. With
`exponential` or `fibonacci`, the cap limits how far the delay can grow across
attempts. A zero value (the default) leaves backoff uncapped.

```yaml
feature:
  endpoint: localhost:9000
  retry:
    backoff: 1s
    strategy: exponential
    attempts: 10
    max_backoff: 30s
```

HTTP `StatusCodes` and gRPC `Codes` are optional replacement lists for failure
classification. When omitted, the default lists below apply. When set, only the
configured values are retryable, so include the defaults as well when extending
rather than replacing default behavior. HTTP values must be 4xx or 5xx status
codes. gRPC values must be non-OK `codes.Code` values.

Default retry policy is intentionally conservative:

- HTTP retries side-effect-safe methods (`GET`, `HEAD`, `OPTIONS`) or requests with a `Request-Id`.
- HTTP retries response/status failures only for `429 Too Many Requests` and `503 Service Unavailable`, plus selected transport errors classified by `retryablehttp.DefaultRetryPolicy`.
- gRPC retries AIP-style read methods named `Get*` or `List*`, or calls with a `Request-Id`.
- gRPC retries only `Unavailable` by default.

HTTP retryable responses with a valid `Retry-After` delay greater than the
minimum jittered backoff suppress another attempt and return the current
response. gRPC retryable status errors with `google.rpc RetryInfo.retry_delay`
use the same suppression policy.

`Request-Id` identifies the logical request, not an individual wire attempt.
Services that allow retried writes should treat it as the idempotency key and
deduplicate repeated attempts when duplicate processing would be unsafe.
