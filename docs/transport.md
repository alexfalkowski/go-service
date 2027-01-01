# 🌐 Transport

[← Back to README](../README.md)

Enable HTTP or gRPC in your [server configuration](#transport-configuration-servers). Add `signal.Register(registerRoutes)` to your service module alongside `module.Server`. Declare the dependencies you need as parameters of `registerRoutes`.

| To serve | Request |
| --- | --- |
| HTTP resources with content negotiation | `*rest.Server` from `net/http/rest` |
| RPC methods over HTTP | `*rpc.Server` from `net/http/rpc` |
| HTML pages and [HTMX fragments](#http-mvc-with-htmx) | `*mvc.Server` from `net/http/mvc`. Your application must provide `io.FS` and `*mvc.Layout` with full and partial templates. |
| Other HTTP handlers | `*http.Router` from `net/http` |
| Native gRPC methods | `grpc.ServiceRegistrar` from `net/grpc` for your generated service and [`*grpc.MethodPolicy`](#grpc-method-policy) for access rules |

To receive CloudEvents, inject `*events.Receiver` from `transport/http/events` into your registration function. Call `receiver.Register(ctx, "/events", handleEvent)` and return any error. The POST route requires [webhook configuration](webhooks.md) and accepts signed events in structured HTTP encoding. If webhook verification is unavailable, registration fails and the route stays unregistered. The webhook signature authenticates the request, so the route skips transport token and access checks.

To send events, register a sender for the destination in your application module. Use the injected `*hooks.Webhook` from `transport/http/hooks` for signed deliveries. Set the destination with `net/http/events.ContextWithTarget` and pass that context to `sender.Send(ctx, event)`. Use the default structured HTTP encoding unless the destination requires `WithSenderEncoding(SenderEncodingBinary)`.

For signed events, configure retries with `net/http/events.ContextWithRetriesConstantBackoff`. Each SDK attempt keeps the same `Webhook-Id` and signs the payload again. HTTP retries reuse the original signature, which can expire during backoff. Leave HTTP retries disabled or use `http.WithClientRetry(cfg, retry.SafeMethods)` from `transport/http` and `transport/http/retry` to exclude POST requests.

See [Tokens](tokens.md) for authentication and access control on your other routes.

## Migrating transport imports

Update these Go import paths relative to `github.com/alexfalkowski/go-service/v4`. Move the configuration blocks for [debug endpoints](debug.md#migrating-an-existing-service) and [webhooks](webhooks.md#migrating-an-existing-service) to `transport.debug` and `transport.hooks`.

| Previous path | Current path |
| --- | --- |
| `token/access` | `transport/access` |
| `token` authentication policies | [`transport/auth`](tokens.md#selecting-a-token-kind-per-http-route) |
| `token` and its remaining subpackages | `transport/token` and the corresponding subpackages |
| `hooks` | `transport/hooks` |
| `retry` | `transport/retry` |
| `debug` and `debug/http` | `transport/debug` and `transport/debug/http` |

Use `transport/retry` for shared retry settings. Keep your HTTP and gRPC client imports under `transport/http` and `transport/grpc`.

### Migrating request metadata

Use `meta.ServiceMethod(ctx)` to identify the HTTP route or gRPC method in your handler. Update any [per-operation quotas](limiter.md) to use `service-method`.

To include application metadata in [operation logs](telemetry.md#operation-logs), use the root `meta` package. Keep field names stable and put request-specific data in the values.

## Sharing an HTTP client

Share one `*http.Client` across REST, RPC, CloudEvents and SDK calls to the same destination when they use the same credentials, middleware and redirect policy. Rewrapping an instrumented transport can record each request twice.

Register a client for each downstream service with `signal.Constructor`. Request `*content.Content` from `net/http/content` for REST and RPC. Both `module.Server` and `module.Client` supply it. To change the response limit for one destination, use `codecs.WithMaxResponseSize(size)` on the injected codecs.

Check that the destination is configured and validate it with `net/url.ParseSecureURL` from go-service before sending credentials. Apply its TLS, timeout, [breaker](#circuit-breakers-client-side), [retry](#client-retries) and [authentication](tokens.md#authenticate-outbound-requests) settings in your client constructor.

Pass the incoming request context to downstream calls so they contribute to the same [operation summary](telemetry.md#operation-logs). For example, given your inventory service's `*rest.Client` and a complete item URL, fetch an item with the following call.

```go
var item Item
err := inventory.Get(ctx, itemURL, rest.Options{
    Accept:   media.JSON,
    Response: &item,
})
if err != nil {
    return err
}
```

REST methods take complete URLs. RPC appends a method path such as `/inventory.v1.Inventory/GetItem` to the base URL. For a sequence of values, see [HTTP streaming](#http-streaming-ndjson).

By default, HTTP clients follow redirects only within the same origin. To inspect redirects yourself, use `http.WithClientRedirect` with `net/http.IgnoreRedirect` from go-service. For a client without token injection, pass nil to use Go's standard redirect policy. CloudEvents always restricts redirects to the same origin.

## HTTP content types

For a single REST or RPC request, set `Content-Type` to the body format and `Accept` to the response format. For example, to send JSON and receive YAML, use `Content-Type: application/json` and `Accept: application/yaml`.

- For REST, set `ContentType: media.JSON` and `Accept: media.YAML` in the request's `rest.Options`.
- For HTTP RPC, apply `rpc.WithClientContentType(media.JSON)` and `rpc.WithClientAccept(media.YAML)` in your application's RPC client constructor. These defaults apply to all unary calls through that client.

| Format | Media types | Use for |
| --- | --- | --- |
| Structured text | `application/json`, `application/hjson`, `application/yaml` | Requests and responses |
| Plain text and bytes | `text/plain`, `application/octet-stream` | Requests and responses |
| Binary protobuf | `application/proto`, `application/pb`, `application/protobuf`, `application/protobin`, `application/pbbin` | Requests and responses |
| Protobuf JSON | `application/protojson`, `application/pbjson` | Requests and responses |
| Protobuf text | `application/prototext`, `application/prototxt`, `application/pbtxt` | Requests and responses |
| TOML, MessagePack and gob | `application/toml`, `application/vnd.msgpack`, `application/gob` | Responses only |

Without `Content-Type`, send JSON. An invalid, unknown or response-only request format gives HTTP 415. Reserve `text/error` for error responses.

Put the preferred response type first in `Accept`. An invalid or unknown type falls back to JSON. If you omit `Accept`, the response uses the request format. For streams, use [NDJSON](#http-streaming-ndjson).

## HTTP streaming (NDJSON)

Use a streaming route to send a sequence of values. To stream requests as well as responses, use HTTP/2.

| To stream | Register on the injected server | Protocol |
| --- | --- | --- |
| REST responses only | `StreamGet` or `StreamRoute` | HTTP/1.1 or HTTP/2 |
| REST requests and responses | `StreamPost`, `StreamPut`, `StreamPatch` or `StreamRouteRequest` | HTTP/2 |
| RPC requests and responses | `StreamRoute` on `*rpc.Server` | HTTP/2 |

In a response-only REST handler, call `Send` for each result. In a bidirectional REST or RPC handler, use `Recv` to read the next request and `Send` to reply.

For example, use your service's `*rest.Client` to send a request and receive a response on the same HTTP/2 stream.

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

Import `context` from go-service, and `rest` and `media` from its `net/http` packages. Handle the returned error before using the response. The configured client transport must negotiate HTTP/2, including h2c where applicable.

Set both media types to `application/x-ndjson`. An unknown or malformed request type is rejected. Streaming responses are uncompressed.

With [HTTP retries](#client-retries) enabled, the initial request for a response-only stream such as `StreamGet` can be retried before your response handler starts. Bidirectional requests send a body that cannot be replayed. Once your handler starts reading a response, a failure ends the stream. Your application decides whether to reconnect.

### Plan for long-running streams

- Use HTTP/2 for bidirectional streams. HTTP/1.x returns 505. Response-only routes also support HTTP/1.1 chunked responses. A `HEAD` request matching a streaming `GET` returns headers without starting the stream.
- Set `max_receive_size` for the largest individual value you accept. It does not cap the total stream size. A configured [limiter](limiter.md) charges for opening the stream and for each message.
- Set [read and write timeouts](#transport-configuration-servers) for inactivity. Both default to 30 seconds. Sending a result renews the write deadline. On bidirectional streams, sending or receiving a message renews both deadlines. Use the client request context to limit the total duration.
- Treat a broken connection as an incomplete response. Once headers have gone out, a server error aborts the stream. Check the access log and trace for the cause. Aborted streams can be missing from HTTP server metrics.
- During shutdown, stop waiting on upstream work when `ctx.Done()` fires. An active read ends when draining starts. A blocked write can last until the write deadline. If shutdown times out, clients can see a connection error or an HTTP/2 reset. Reconnect to a serving instance.

## gRPC method policy

**Methods are public unless a method or service policy requires authentication.** Set [the token kind and permission for a service or method](tokens.md#selecting-a-token-kind-per-grpc-method) on the injected `*grpc.MethodPolicy` during registration. Use `policy.SetAuth(name, auth.None)` to exempt one RPC on a protected service from authentication and access control while keeping logging and rate limits.

Reserve `Operation` and `OperationService` for infrastructure such as health checks. Operations skip request telemetry, verification and access control. Unary operations also skip metadata extraction and limiting. Operation streams keep metadata extraction and limiting. An explicit token requirement overrides these exemptions in either registration order.

### Migrating gRPC authentication

Remove `transport.grpc.token.kind` and import `github.com/alexfalkowski/go-service/v4/transport/auth`. For each service that previously relied on the transport default, call `policy.SetServiceAuth(desc, auth.JWT, "reports:read")` or select the appropriate kind. A method override wins regardless of registration order.

Use `registrar.RegisterService(desc, impl)` for ordinary services. It preserves any configured policies. To clear a previously configured service default, call `policy.SetServiceAuth(desc, auth.None)`. Explicit method overrides still apply.

Configure [access grants](tokens.md#access-control-casbin) for every protected method, including internal queries and ingestion RPCs. Every gRPC `opaque` block needs its own [registry](tokens.md#opaque-integration-tokens).

## HTTP route policy

**Routes are public by default.** Use `http.WithRouteAuth(kind, permission)` to require a specific bearer token or a [browser session](tokens.md#browser-sessions) and a matching Casbin grant. Configuring verifiers or an access policy alone leaves routes public.

For raw handlers, request `*http.Router` from `net/http` in your registration function. Here the feed is public, reports require an opaque token, the account route requires a JWT and the dashboard uses a session cookie.

```go
router.HandleRoute("GET /feed", feed)
router.HandleRoute("GET /reports", reports, http.WithRouteAuth(auth.Opaque, "reports:read"))
router.HandleRoute("GET /account", account, http.WithRouteAuth(auth.JWT, "account:read"))
router.HandleRoute("GET /dashboard", dashboard, http.WithRouteAuth(auth.Session, "dashboard:read"))
```

> [!WARNING]
> `http.WithRouteOperation` is for service-owned infrastructure paths, such as the health and metrics routes. An operation normally covers every method on the path. It skips authentication, access control, rate limiting, server request logs, spans and metrics.
>
> **Explicit authentication takes precedence.** When `http.WithRouteAuth` selects `auth.Session`, `auth.Opaque`, `auth.JWT` or `auth.Paseto`, the router ignores `http.WithRouteOperation()` in either order. The route keeps its authentication and Casbin checks, rate limiting and telemetry. That registration grants no exemption to other methods. For example, if you register `GET /feed` as an operation and explicitly require authentication on `POST /feed`, GET remains exempt and POST still requires its selected credential and a Casbin grant.
>
> `http.WithRouteAuth(auth.None)` bypasses transport authentication and access control while retaining rate limiting and normal outcome logging. Omitting the option has the same effect on an ordinary route.

REST and RPC route helpers accept HTTP route options. Select [a credential and a permission](tokens.md#selecting-a-token-kind-per-http-route) for each protected route. If the permission is missing or blank, the route still registers and authenticated requests receive HTTP 403.

For a raw handler that reads or writes a stream, use `http.WithRouteStream` with `http.StreamRequest`, `http.StreamResponse` or `http.StreamBoth`. Choose request streaming only if the handler reads incrementally. Response-only routes keep the usual cumulative request body limit. [REST and RPC streaming routes](#http-streaming-ndjson) select the direction for you.

MVC views and redirects use `mvc.WithRouteAuth(kind, permission)`. Files and asset bundles use `mvc.WithStaticAuth(kind, permission)`. Each call uses only the first permission argument. The last authentication option replaces both the credential and the permission.

### HTTP route cache control

Set `Cache-Control` when registering a route. Choose the option for the type of content you serve.

| Route | Option |
| --- | --- |
| Raw HTTP, REST and RPC, including streams | `http.WithRouteCacheControl(value)` |
| MVC pages and fragments | `mvc.WithRouteCacheControl(value)` |
| Static files, path values and asset bundles | `mvc.WithStaticCacheControl(value)` |

Session routes default to `no-store`. Other routes leave the header unset unless you choose a policy. Use `private, no-store` for sensitive pages. The last option wins and an empty value restores the default. A handler can override the policy. After a permitted rewrite, the destination's policy applies.

For routes with a cache policy, sign-in redirects, authentication failures, rate limits and body size errors use `no-store` unless the policy already includes it. Static file errors also use `no-store`.

MVC supplies the verified session proof in [`.CSRFToken`](tokens.md#implement-the-site-actions) only when the response includes `no-store` at render time. For example, `private, no-store` exposes the proof and `private, no-cache` leaves the field empty. Rendering keeps the selected cache policy.

### Migrating HTTP route options

Remove `transport.http.token.kind` and review every registration that relied on the transport default. Import `github.com/alexfalkowski/go-service/v4/transport/auth` for `auth.Kind`. Give each protected route a [credential and named permission](tokens.md#selecting-a-token-kind-per-http-route). For public routes, omit the option or use `auth.None` to clear an earlier requirement.

| Route | Protected | Explicitly public |
| --- | --- | --- |
| Raw HTTP, REST and RPC | `http.WithRouteAuth(kind, permission)` | `http.WithRouteAuth(auth.None)` |
| MVC views and redirects | `mvc.WithRouteAuth(kind, permission)` | `mvc.WithRouteAuth(auth.None)` |
| Static files and asset bundles | `mvc.WithStaticAuth(kind, permission)` | `mvc.WithStaticAuth(auth.None)` |

For outbound calls, [choose credentials for each destination](tokens.md#authenticate-outbound-requests).

> [!IMPORTANT]
> When migrating raw handlers, register them on the injected `*http.Router` with `HandleRoute` and the appropriate `WithRoute*` options. REST, RPC and MVC register the route policy for you.

## HTTP route misses

Register [MVC status views](#http-status-views) to customize 404 and 405 responses. Matched routes keep control of their responses.

In application middleware, use `policy.IsRouteMiss(req)` to check whether the request matched a route. Save the result before a permitted rewrite if you need to log the original match.

An unknown path returns 404. For a protected RPC registered as `POST /hello`, a `GET /hello` returns 405 with `Allow: POST`, while a `POST /hello` without a valid token returns 401. A matching wildcard or catch-all route follows its registered policy.

When you enable authentication or access control, unmatched requests skip application middleware. On matched routes, keep the HTTP method, host and escaped path unchanged when forwarding the request. For `CONNECT`, preserve the URL host too. Changing these values returns 403, even on public routes or within the same wildcard pattern. You can still edit the query.

Misses use the unary timeout and request body limit, even when the decoded path resembles a streaming route. Metadata parsing and [rate limits](limiter.md#per-path-quotas) can also reject the request before the mux responds.

- Register `server.Error(http.StatusNotFound, controller)` for a missing route. The transport uses `status.WriteError` and its usual `text/error` fallback.
- Register `server.Error(http.StatusMethodNotAllowed, controller)` for a known path requested with an unsupported method. The response keeps HTTP 405 and the mux's `Allow` header. The controller can read the allowed methods with `meta.Response(ctx).Header().Get("Allow")`. API clients, applications without a 405 view and failed renders keep the mux's original plain-text response.

## HTTP request logs

Server requests and standalone client calls produce their own [operation summaries](telemetry.md#operation-logs). Client calls inside a request or job contribute `http.calls` and `http.duration` to the parent summary. Transport errors and responses with status 400 or above also increment `http.errors`.

Search server summaries by `http.route` to group requests such as `GET /repos/{owner}/{repo}`. Use `http.request.method` for the lowercase verb and `url.path` for the actual path.

For standalone client calls, look for the destination hostname in `server.address`. To group calls to different repositories, pass `net/http/meta.WithURLTemplate(ctx, "/repos/{owner}/{repo}")` to the outbound call. The summary uses the template in its message and in `url.template`. The actual path remains visible in `url.path`. Redirects use their own destination and path.

The HTTP RPC helpers identify calls with service-prefixed RPC paths automatically. For example, `POST /greet.v1.Greeter/SayHello` logs as `http: greet.v1.Greeter/SayHello` with `service=greet.v1.Greeter` and `method=SayHello`. Custom registrations and clients can use `net/http.WithRouteRPC()` and `net/http/meta.WithRPCMethod(ctx, "/greet.v1.Greeter/SayHello")`. On outbound RPC calls, an explicit RPC method takes precedence over a URL template. The client infers the method from the path only when neither hint is supplied. For REST and MVC log filters that previously used `service` and `method`, use `http.request.method` with `http.route` on the server or with `server.address` and `url.template` or `url.path` on the client.

## HTTP MVC with HTMX

Before registering views on the injected `*mvc.Server`, check that your application's `io.FS` contains both templates named by `*mvc.Layout`. A missing template can prevent startup.

Serve a full page at a URL that works for direct navigation and ordinary form submissions. For a read-only fragment, register a GET route and target it with `hx-get`. With HTMX loaded in the full layout, this form swaps the results in place. A regular submission loads the full page.

```html
<form action="/search" method="get" hx-get="/search/results"
      hx-target="#results" hx-swap="outerHTML">
  <label for="query">Search</label>
  <input id="query" name="q" type="search">
  <button type="submit">Search</button>
</form>
```

Create the paired views at route registration. Here `search(view)` binds the controller to a view and the results template renders an element with `id="results"` in both layouts.

```go
full, partial := server.NewViewPair("search.tmpl")
cache := mvc.WithRouteCacheControl("no-store")
server.Get("/search", mvc.Action[SearchPage]{Handle: search(full)}, cache)
server.Get("/search/results", mvc.Action[SearchPage]{Handle: search(partial)}, cache)
```

See [HTTP route cache control](#http-route-cache-control) for the default policy and how to inspect a combined value.

For MVC routes that use GET for full pages and PUT for fragments, a controller can use `partial := mvc.IsPut(ctx)`.

Use `http.IsHTMX(meta.Request(ctx))` to check `HX-Request: true`. To push a server-selected URL after a successful fragment response, set `http.HXPushURLKey` on `meta.Response(ctx).Header()`. The pushed URL should serve a full page when opened directly. [HTMX history](https://four.htmx.org/reference/attributes/hx-push-url/)

For a single URL that serves both views, HTMX 4 sends `HX-Request-Type: partial` for targeted swaps. Serve the full view for ordinary requests and history restoration. Add `Vary: HX-Request-Type` to both variants when that header selects the view, and include any additional request headers used to make the selection. [HTMX request types](https://four.htmx.org/reference/headers/HX-Request-Type/) · [HTMX caching](https://four.htmx.org/docs/#caching)

### HTMX writes

Put the [session proof](tokens.md#implement-the-site-actions) in the full layout. In the site’s shared script, use [HTMX 4’s request event](https://four.htmx.org/reference/events/htmx-config-request/) to send it only on same-origin writes.

```js
document.addEventListener("htmx:config:request", (event) => {
    const { request } = event.detail.ctx;
    const target = new URL(request.action, document.baseURI);
    const writes = ["POST", "PUT", "PATCH", "DELETE"];
    if (target.origin !== location.origin || !writes.includes(request.method.toUpperCase())) {
        return;
    }

    const token = document.querySelector('meta[name="csrf-token"]')?.content;
    if (token) {
        request.headers["X-CSRF-Token"] = token;
    }
});
```

### Redirect a GET route

Use `server.Redirect` when a route only sends visitors to a fixed local path. For example, redirect the home page to Logs with HTTP 302.

```go
server.Redirect("/{$}", "/logs", http.StatusFound, mvc.WithRouteAuth(auth.None))
```

The pattern `/{$}` matches only the root, so a mistyped path such as `/logz` still reaches the 404 handler. The redirect sends an empty body. You can use the same authentication, session redirect and cache options as on other MVC routes.

Choose 301, 302, 303, 307 or 308 and a [fixed local destination](#sign-in-redirects). Registration returns `false` for an unsupported status, an invalid destination, disabled MVC or a conflicting `mvc.WithRouteRedirect` option. Use that option on an action when a controller must succeed before the redirect.

### Sign-in redirects

Choose the sign-in destination per route. For example, these actions share a [session manager](tokens.md#sign-in-and-protect-a-page) and use different responses when the session is missing or expired.

```go
server.Get("/dashboard", dashboard, mvc.WithRouteAuth(auth.Session, "dashboard:read"), mvc.WithSessionRedirect("/sign-in"))
server.Get("/reports", reports, mvc.WithRouteAuth(auth.Session, "reports:read"), mvc.WithSessionRedirect("/staff/sign-in"))
server.Get("/account", account, mvc.WithRouteAuth(auth.Session, "account:read"))
```

Register each destination as a public GET on the request’s host. Browsers get a 303. Requests with `HX-Request: true` get an empty 204 with [`HX-Redirect`](https://four.htmx.org/reference/headers/HX-Redirect/) so HTMX navigates the whole window. The account route keeps its 401 response. A disabled session store or an unregistered or protected destination also gives 401. A signed-in user without the required grant gets 403.

Use `server.Post("/sign-in", login, mvc.WithRouteRedirect("/dashboard"))` to send a single 303 on success. The controller can return a nil view and model. Leave writing the response to MVC. Errors still go through `OnFailure` and the registered status views.

Both options require a fixed, clean absolute path on this site. External URLs, query strings and paths requiring escaping are invalid. With an invalid `WithRouteRedirect` destination, route registration returns `false` and skips the action. With an invalid `WithSessionRedirect` destination, the route stays protected and unauthenticated requests receive 401. Never take the destination from request parameters.

Keep each method’s policy independent. For example, protecting `GET /events` and `PUT /events` leaves a signed [webhook](webhooks.md) on `POST /events` and OTLP authentication unchanged. Bearer routes still challenge unauthenticated requests with 401, including HTMX requests.

## HTTP MVC errors

Use `OnFailure` to keep a visitor's input on screen after an error. Return the view and page model with the error from your action's `Handle` function. Choose a safe message and HTTP status for the visitor. Keep diagnostic details in the service logs.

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

Here `search` binds the query to `SearchPage` before fetching results and returns `(*mvc.View, *SearchPage, error)`. The timeout response renders the selected query with no results and sends HTTP 503. In the view, render the message inside `{{ with .Error }}` so it appears only on a failure response.

For a standard error view, leave `Error.Model` nil. MVC then passes the `*mvc.Error[M]` itself as `.Model`, so the template can read `.Model.Code` and `.Model.Message`.

For a shared error page, [register a status view](#http-status-views). MVC uses it when an action has no `OnFailure` response. Without a matching view, the visitor receives the error status with an empty body.

If the request deadline expires before rendering, the timeout takes precedence over the action result. Cancellation produces an empty 499. Allow enough time in `options.write_timeout` to render the page and send it.

When migrating from `OnError`, use `OnFailure` and read `failure.Err`. Display `.Error.Message` in templates that used `mvcModelError`.

### HTTP status views

Register an error page on the injected `*mvc.Server` during route setup. For example, show a localized 429 when the rate limiter rejects a request. Add a `slow_down` key to your [catalog](#http-mvc-localization), such as `slow_down: Please wait` in `active.en.yaml` and `slow_down: Bitte warten` in `active.de.yaml`.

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

Here `http`, `meta` and `mvc` refer to the framework's `net/http`, `net/http/meta` and `net/http/mvc` packages. Both layouts can render the same block from `errors/limit.tmpl`.

```gotemplate
{{ define "content" }}
  <p role="alert">{{ .Error.Code }} {{ .Localizer.Text "slow_down" }}</p>
{{ end }}
```

For sites that use PUT for in-page updates, select the fragment with `mvc.IsPut(ctx)`. Add fields to `RateLimitPage` if your layout needs site metadata. You can set headers in the controller. Leave the response body to MVC.

To test the error view, request HTML with `Accept: text/html` or send `HX-Request: true`. Confirm that a rate-limited request still returns 429 and carries the rate limit headers. Show `.Error.Message` in the template and look for the original cause in request diagnostics.

If you see the standard error response, check the following.

- Register a controller for the exact status (400–599). The last registration wins. An action's `OnFailure` takes priority.
- In a raw handler, call `status.WriteError` before sending headers or body. A missing view or failed template falls back to the original error response.
- Use only data available when the error occurred. For example, a 429 can precede your language middleware or body validation. Use `Accept-Language` and avoid depending on the request body.
- If a request ends before the [route error](#http-route-misses) page is ready, expect an empty 499 for cancellation or an empty 504 for a deadline.

#### Migrating a 404 controller

Replace `server.NotFound(controller)` with `server.Error(http.StatusNotFound, controller)` and change any explicit `mvc.NotFoundController[M]` types to `mvc.ErrorController[M]`. The controller signature stays the same. The registration now covers unmatched routes, 404s from `status.WriteError` and unhandled MVC action failures mapped to 404. Use `.Error.Code` and `.Error.Message` in templates that previously read `.Meta.mvcModelError`.

## HTTP MVC assets

Declare assets with `mvc.NewAssets`. Use the same embedded `io.FS` that provides the MVC views. Each asset has a name used in templates and exactly one source. Set `File` to serve a file as-is, `Manifest` to assemble a text template at startup, or `EntryPoint` to bundle JavaScript at startup.

```go
// NewAssets loads and fingerprints the embedded Logs assets at startup.
func NewAssets(fsys io.FS) (*mvc.Assets, error) {
    assets := []mvc.Asset{
        {Name: "logs.css", File: "static/logs.css"},
        {Name: "error.css", Manifest: "styles/error.tmpl"},
        {Name: "site.js", EntryPoint: "assets/scripts/site.js"},
    }

    return mvc.NewAssets(fsys, "/assets", assets, mvc.WithStaticAuth(auth.None))
}
```

Embed your entry point and its modules with `//go:embed`. Load the result with a regular `<script>` tag. Use relative module paths and literal dynamic imports such as `import("./labels.js")`. Runtime paths, import attributes, legacy import assertions and `import.meta` prevent startup. For multiple bundles, give each entry point a distinct name. A CSS-only site can omit JavaScript.

In the app's go-signal module, add `signal.Constructor(NewAssets)`. MVC mounts the asset routes at startup when a filesystem and a valid layout are configured. Asset routes are public unless you set `mvc.WithStaticAuth` to a required kind. The same options apply to `mvc.NewAssets`, `server.StaticFile` and `server.StaticPathValue`. For example, this route requires a JWT and a Casbin grant for `reports:read`.

```go
server.StaticPathValue("/reports/{file}", "file", "reports", mvc.WithStaticAuth(auth.JWT, "reports:read"))
```

During the first rolling deployment from `server.StaticFile` to `mvc.NewAssets`, a legacy replica can serve cacheable old bytes under a new fingerprint. Choose a rollout sequence before publishing new asset URLs.

- **Keep the existing prefix.** Replace the manual routes with `mvc.NewAssets` on each replica. Keep the asset bytes and the URLs rendered by templates stable until every replica serving the prefix validates fingerprints. Then publish the new asset versions.
- **Use a new prefix.** Choose a prefix outside all legacy static routes, including wildcard routes. Mount the new prefix on every replica while templates continue to render the old URLs. Switch templates to the new prefix once every replica serves it. Keep the old routes available for pages that still reference them.

If the MVC-provided `assetURL` would change the URLs during the first stage, keep templates on literal legacy URLs or a separately named legacy helper. Remove the app's legacy `assetURL` decorator when templates switch to using the MVC-provided helper.

A JavaScript or CSS manifest is a Go text template. Its `include` function inserts the file's raw contents at that position. Include paths are relative to the root of the embedded filesystem. The manifest controls script order and CSS cascade order. Embed the manifest and its fragments in the app's filesystem. The ordinary Go build includes them through `//go:embed`.

```gotemplate
{{include "scripts/time.js"}}
{{include "scripts/logs.js"}}
```

The layout can reference the assets by name.

```gotemplate
<link rel="stylesheet" href="{{assetURL "logs.css"}}">
<script defer src="{{assetURL "site.js"}}"></script>
```

Use the URL from `assetURL` so browsers fetch the new version when the file changes. A versioned URL looks like `/assets/site.js?v=<sha256>`. Omitting `v` serves the current version. A duplicate, malformed or mismatched version returns 404 with `Cache-Control: no-store`, regardless of the [static cache policy](#http-route-cache-control).

If startup fails, check the named asset's file, manifest or JavaScript imports. If a page fails to render, check that each name in `assetURL` matches a registered asset.

### Inline CSS for error pages

When a rate limiter returns `429 Too Many Requests`, it can also reject a stylesheet request. Give the error view a small, self-contained bundle. For example, the `styles/error.tmpl` manifest declared above can reuse two files.

```gotemplate
{{include "styles/base.css"}}
{{include "styles/error.css"}}
```

If the layout uses `{{block "site-assets" .}}…{{end}}` for its usual stylesheet link, override that block in the error view. Keep CSS files out of `mvc.NewLayout`.

```gotemplate
{{define "site-assets"}}
  <style>{{inlineCSS "error.css"}}</style>
{{end}}
```

Use `inlineCSS` for the registered error stylesheet. Avoid `@import` and external `url(...)` references if the page must work without additional requests.

Use only trusted, application-owned CSS. MVC inserts the content as `html/template.CSS` without sanitizing it. The name must identify a registered `.css` asset declared with `File` or `Manifest`. Unknown names, other asset types, JavaScript entry points, and content containing `</style` in any letter case fail view rendering.

## HTTP MVC localization

See [Localization (i18n)](i18n.md) for message files and how to share a catalog across views, workers and CLI commands.

Provide a `*i18n.Catalog` in your service module alongside your `io.FS` and `*mvc.Layout` providers. MVC uses the injected catalog automatically. No top-level configuration block is required.

Use `.Localizer` in your template to render the title, greeting and task count from the [example catalog](i18n.md#message-files).

```gotemplate
<html lang="{{ .Localizer.Tag }}">
<h1>{{ .Localizer.Text "page_title" }}</h1>
<p>{{ .Localizer.Message "greeting" .Model }}</p>
<p>{{ .Localizer.Plural "tasks" .Model.Count nil }}</p>
```

Give the model a `Name` and a `Count` for this page. If a plural message needs variables besides `.PluralCount`, pass a model with all the variables in place of `nil`. Keep HTML in the view so translations and values are escaped as text.

A missing translation falls back to the default language. If rendering fails, check that the default catalog contains the key, all variables are present and the count is valid. The visitor receives no partial page.

By default, MVC uses the visitor's `Accept-Language` header and falls back to the catalog default. To prefer a language from a URL, cookie or profile, apply `mvc.WithLanguage(ctx, preference)` in middleware before the MVC handler runs. An invalid preference is ignored.

Localized pages and fragments include `Content-Language` and `Vary: Accept-Language`. Use a private cache policy when the language depends on the signed-in user. Rebuild and restart the service to publish translation changes. Keep template keys in the catalog because `goi18n extract` scans Go definitions only.

## Transport configuration (servers)

Choose a listen address and timeout for each transport your service uses. This example enables both HTTP and gRPC. Add [`transport.debug`](debug.md) to enable a separate diagnostic listener.

```yaml
transport:
  http:
    address: tcp://localhost:8000
    timeout: 10s
  grpc:
    address: tcp://localhost:9000
    timeout: 10s
```

Omit a transport's block to disable it. Setting only a timeout enables a listener on the default address, `tcp://:8080` for HTTP or `tcp://:9090` for gRPC. Use `<network>://<address>` or a TCP address such as `:8000`.

### Set timeouts for requests and streams

Set `timeout` to bound the time available to a non-streaming HTTP handler or unary gRPC method. Both default to `30s`. For streams, use client cancellation and [stream inactivity timeouts](#plan-for-long-running-streams).

- **HTTP** uses `read_timeout`, `write_timeout`, `idle_timeout` and `read_header_timeout` under `transport.http.options`. Initial socket timeouts and streaming inactivity limits default to `30s`. For ordinary responses, the default write deadline is 30 seconds after the request context deadline. Set `write_timeout` to limit the whole response or `0s` to disable it.
- **gRPC** can keep a stream open during shutdown, including while a handler waits to receive a message. Arrange for streams to finish within the [shutdown deadline](cli.md#choose-a-command). After that deadline the server closes remaining connections and clients see a transport error.

### Limit incoming data

Set `max_receive_size` for each server. The default is `4MB`, including when set to zero. The limit applies to an HTTP request body (including MVC forms), a unary gRPC request or one inbound message on a gRPC or bidirectional HTTP stream. Set [outbound response limits](#sharing-an-http-client) separately.

This example accepts HTTP bodies up to 2 MB and gRPC messages up to 3 MB.

```yaml
transport:
  http:
    max_receive_size: 2MB
  grpc:
    max_receive_size: 3MB
```

### Tune connections

Use `transport.grpc.options.max_concurrent_streams` to change the default of 64 concurrent streams per client connection. Set it to `"0"` for no limit. To adjust heartbeats, set `keepalive_ping_time` for the interval between pings and `keepalive_ping_timeout` for the wait for an acknowledgement.

For HTTP/2, set `http2_max_concurrent_streams` to a decimal count or `"0"` to keep Go's default. Allow at least `65535B` per connection and `1B` per stream for receive buffers. Both sizes have a maximum of `2147483647B`. Zero or out-of-range sizes select the default of `1048576B`.

This example allows up to 128 concurrent HTTP/2 streams per connection and sends gRPC keepalive pings every ten seconds.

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

Use [source strings](configuration.md#source-strings) for the certificate, private key and CA on each listener.

```yaml
transport:
  http:
    tls:
      cert: file:/run/secrets/cert.pem
      key: file:/run/secrets/key.pem
      ca: file:/run/secrets/rootCA.pem
  grpc:
    tls:
      cert: file:/run/secrets/cert.pem
      key: file:/run/secrets/key.pem
      ca: file:/run/secrets/rootCA.pem
```

On each server, configure both `cert` and `key`. Add `ca` to require and verify client certificates for mutual TLS. A CA alone fails startup. Clients connecting to these listeners need TLS 1.3 or newer.

On outbound clients, use `ca` to trust a private certificate authority. Set `server_name` when the dial address differs from the certificate's DNS name. Outbound clients support TLS 1.2 and newer.

Without client TLS, gRPC connections are unencrypted. Restrict that setup to local traffic or connections secured by your platform.

## Forwarded IPs and reflection

> [!WARNING]
> HTTP and gRPC metadata extraction intentionally trusts common forwarded IP headers/metadata such as `X-Forwarded-For`, `X-Real-IP`, `CF-Connecting-IP`, and `True-Client-IP`. Services that rely on extracted IPs for logging, policy, or rate limiting should only receive traffic through trusted edge infrastructure that strips or overwrites client-supplied forwarding headers.

> [!WARNING]
> gRPC server reflection is always enabled. Restrict access with bind addresses, TLS client authentication, ingress policy, firewall rules or service-mesh authorization if the service should only be discoverable internally.

## Circuit breakers (client-side)

Use a breaker to stop sending traffic to a failing dependency while it recovers.

| Client | Calls that share a breaker | Failures counted by default |
| --- | --- | --- |
| HTTP | Same method and host | Transport errors, HTTP 429 and 5xx responses |
| gRPC | Same fully qualified method | `Unavailable`, `DeadlineExceeded`, `ResourceExhausted` and `Internal` |

Handle failed HTTP responses as usual. Requests whose deadline has already expired do not count toward opening the HTTP breaker.

Set `breaker` on the downstream client you want to protect. For example, a feature provider that uses the configured breaker can stop sending calls after four consecutive failures.

```yaml
feature:
  endpoint: localhost:9000
  breaker:
    max_requests: 2
    interval: 15s
    timeout: 5s
    consecutive_failures: 4
```

Apply the provider's breaker settings to its downstream HTTP or gRPC client with `WithClientBreaker`. Omit the `breaker` block to disable it.

In this example, four consecutive failures open the breaker. Counts reset every 15 seconds while the breaker is closed. After five seconds open, the client allows up to two concurrent probes to check for recovery. Zero values keep the defaults.

To open the breaker based on the proportion of failed requests, set `failure_ratio` and `min_requests`. Choose a ratio greater than zero and at most one. It takes precedence over `consecutive_failures`.

```yaml
feature:
  endpoint: localhost:9000
  breaker:
    failure_ratio: 0.5
    min_requests: 10
```

The breaker counts every request it admits in the current interval, including requests still in flight. Here, if it admits ten requests at once, five failures can open the breaker while the other five requests are still running.

If your client uses a transport-specific breaker policy, supply the complete list of HTTP `status_codes` or gRPC `codes` to count as failures. Include any defaults you want to keep.

## Client retries

Set `retry` on the downstream client. This example allows up to three attempts when the feature provider uses the configured retry policy.

```yaml
feature:
  endpoint: localhost:9000
  retry:
    timeout: 1s
    backoff: 100ms
    attempts: 3
    strategy: exponential
```

Apply the provider's retry settings to its downstream HTTP or gRPC client with `WithClientRetry`. Omit the `retry` block to disable retries.

Count the initial call in `attempts`. Zero or one allows only that call. More than ten attempts fails validation.

Choose a delay strategy. The default, `constant`, uses the same base `backoff` for every wait. With `exponential`, the delay doubles on each retry. With `fibonacci`, the multiples are 1, 1, 2, 3, 5 and so on. All strategies add jitter.

Set a request context deadline to limit the whole operation, including backoff. For unary gRPC, `retry.timeout` limits each attempt. For HTTP, set a request deadline or `http.Client.Timeout`. HTTP ignores `retry.timeout`.

`max_backoff` caps the per-attempt backoff duration before jitter. With `exponential` or `fibonacci`, the cap limits how far the delay can grow across attempts. A zero value (the default) leaves backoff uncapped.

```yaml
feature:
  endpoint: localhost:9000
  retry:
    backoff: 1s
    strategy: exponential
    attempts: 10
    max_backoff: 30s
```

Check which calls can be repeated safely before enabling retries.

| Client | Eligible calls | Default retry conditions |
| --- | --- | --- |
| HTTP | `GET`, `HEAD`, `OPTIONS` or a request with `Request-Id` | HTTP 429, HTTP 503 or selected transport errors |
| gRPC | Methods named `Get*` or `List*`, or a call with `Request-Id` | `Unavailable` |

To customize a transport-specific retry policy, supply the complete list of HTTP `status_codes` (4xx or 5xx) or gRPC `codes` (non-OK), including any defaults you want to keep.

If the server requests a longer wait than the minimum jittered backoff, the client returns the current response or error. Check `Retry-After` on HTTP responses or `google.rpc.RetryInfo.retry_delay` on gRPC errors.

Reuse the same `Request-Id` for every attempt at a logical operation. For writes, deduplicate by that ID whenever repeating the operation would be unsafe.
