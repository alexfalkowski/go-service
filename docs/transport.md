# 🌐 Transport

[← Back to README](../README.md)

Enable HTTP or gRPC in your [server configuration](#transport-configuration-servers). With `module.Server`, go-signal supplies the servers to your registration functions and manages startup and shutdown. Choose the API your service needs.

- gRPC (<https://grpc.io/>)
- HTTP REST abstraction (`net/http/rest`) using content negotiation
- HTTP RPC abstraction (`net/http/rpc`) using content negotiation
- HTTP MVC helpers (`net/http/mvc`)
- CloudEvents (<https://github.com/cloudevents/sdk-go>)

To receive CloudEvents, inject `*events.Receiver` from `transport/http/events` into your registration function. Call `receiver.Register(ctx, "/events", handleEvent)` and return any error. The POST route requires [webhook configuration](webhooks.md) and accepts signed events in structured HTTP encoding. If webhook verification is unavailable, registration fails and the route stays unregistered. The webhook signature authenticates the request, so the route skips transport token and access checks.

To send an event, set the destination with `net/http/events.ContextWithTarget` and pass the resulting context to `sender.Send(ctx, event)`. The sender uses structured HTTP encoding by default. Choose `WithSenderEncoding(SenderEncodingBinary)` for destinations that require binary mode.

For signed events, configure retries with `net/http/events.ContextWithRetriesConstantBackoff`. Each SDK attempt keeps the same `Webhook-Id` and signs the payload again. HTTP retries reuse the original signature, which can expire during backoff. Leave HTTP retries disabled or use `http.WithClientRetry(cfg, retry.SafeMethods)` from `transport/http` and `transport/http/retry` to exclude POST requests.

See [Tokens](tokens.md) for authentication and access control on your other routes.

## Migrating transport imports

Update these Go import paths relative to `github.com/alexfalkowski/go-service/v4`. Move the configuration blocks for [debug endpoints](debug.md#migrating-an-existing-service) and [webhooks](webhooks.md#migrating-an-existing-service) to `transport.debug` and `transport.hooks`.

| Previous path | Current path |
| --- | --- |
| `token/access` | `transport/access` |
| `token` authentication policies | [`transport/auth`](tokens.md#upgrading-go-token-constructors) |
| `token` and its remaining subpackages | `transport/token` and the corresponding subpackages |
| `hooks` | `transport/hooks` |
| `retry` | `transport/retry` |
| `debug` and `debug/http` | `transport/debug` and `transport/debug/http` |

If you imported both retry packages, use a single `github.com/alexfalkowski/go-service/v4/transport/retry` import for `retry.Config`, `retry.NewBackoff`, `retry.Do` and `retry.DoValue`.

Keep existing imports under `transport/http` and `transport/grpc`. Those packages still provide the protocol adapters.

### Migrating request metadata

Use `meta.ServiceMethod(ctx)` for the HTTP route or gRPC method and [`service-method` for per-operation quotas](limiter.md). The transports no longer store a separate protocol attribute. The `TransportKey`, `WithTransport`, `Transport` and `TransportServiceMethod` APIs have been removed.

Use the root `meta` package for `Pair`, `NewPair`, `WithAttributes` and `Error` in place of the `net/http/meta` wrappers. Replace `WithSystem`, `WithService`, `WithMethod`, `WithCode` and `WithDuration` with `meta.NewPair` and the corresponding key, such as `meta.NewPair(meta.MethodKey, value)`.

Replace `storage.Clone()` with `storage.AddPairs()` for a writable shallow copy of a `meta.Storage` map, even when `storage` is nil. Use `maps.Clone(storage)` if you want a nil input to stay nil.

## Sharing an HTTP client

Share one `*http.Client` across REST, RPC, CloudEvents and SDK calls to the same destination when they use the same credentials, middleware and redirect policy. Rewrapping an instrumented transport can record each request twice.

Your application provides the client for each downstream service. Both `module.Server` and `module.Client` supply `*content.Content` from `net/http/content` for REST and RPC. To set a different response limit for one client, use `codecs.WithMaxResponseSize(size)` on the injected codecs.

When migrating from `NewClientFromConfig`, handle an absent client configuration in your service and validate the endpoint with go-service's `net/url.ParseSecureURL` before sending credentials. Apply the destination's TLS, timeout, [breaker](#circuit-breakers-client-side), [retry](#client-retries) and [token](tokens.md#sending-a-provisioned-bearer) settings in your client constructor.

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

The HTTP transport follows same-origin redirects by default. Use `http.WithClientRedirect` with go-service's `net/http.IgnoreRedirect` to return all redirects to the caller. Clients without token injection can use the standard Go redirect policy by passing nil. CloudEvents always limits redirects to the same origin.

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
> - Unknown or invalid media types fall back to JSON selection only for outbound (`Accept`-driven) negotiation. An absent request `Content-Type` still defaults to JSON, but an unknown or invalid one is rejected with HTTP 415 rather than decoded as a different format than the caller declared.
> - `text/error` is reserved for error responses and should not be sent by clients as a request content type.
>
> `application/toml`, `application/vnd.msgpack`, and `application/gob` can be resolved as media types and remain valid response codecs, but REST/RPC request-body decoding — for both single-value and streaming (NDJSON) requests — rejects them with HTTP 415. This follows the decoder-bounds rule documented in `net/http/content/unary`'s package documentation: a codec is admissible for decoding untrusted input only when it is both ratio-bounded and depth-bounded, which TOML, msgpack, and gob are not.

## HTTP streaming (NDJSON)

REST and RPC support streaming routes alongside the single-value helpers above, for responses (and, over HTTP/2, requests) that arrive as a sequence of values instead of one buffered payload:

| single-value                                                                        | streaming                                                                                                   | direction     | HTTP/2 required |
| ----------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- | ------------- | --------------- |
| `rest.Server.Get`/`rest.Server.Route`                                               | `rest.Server.StreamGet`/`rest.Server.StreamRoute`                                                           | send-only     | no              |
| `rest.Server.Post`/`rest.Server.Put`/`rest.Server.Patch`/`rest.Server.RouteRequest` | `rest.Server.StreamPost`/`rest.Server.StreamPut`/`rest.Server.StreamPatch`/`rest.Server.StreamRouteRequest` | bidirectional | yes             |
| `rpc.Server.Route`                                                                  | `rpc.Server.StreamRoute`                                                                                    | bidirectional | yes             |

On the server, a send-only REST handler calls `Send` on a `*rest.Stream[Res]`. Bidirectional handlers use `*rest.RequestStream[Req, Res]` or `*rpc.RequestStream[Req, Res]` to receive requests with `Recv` and send responses with `Send`.

On the REST client, a `rest.StreamHandler` receives a `*rest.ResponseStream` for reading responses. A `rest.RequestStreamHandler` receives a `*rest.RequestResponseStream` for sending requests and reading responses. These types alias the shared client types used by `content.Content.Stream` and `content.Content.RequestStream`.

For a bidirectional POST, given a configured `*rest.Client` named `c`, an HTTP/2 endpoint `url`, and application-defined `request` and `response` models:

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

Use `application/x-ndjson` for newline-delimited JSON values. Streaming requests reject unknown or malformed media types.

> [!NOTE]
>
> - Bidirectional streaming routes require HTTP/2 (including h2c); a request over HTTP/1.x is rejected with `505 HTTP Version Not Supported` before the handler runs. Send-only streaming routes have no such requirement and stay fully supported on HTTP/1.1 chunked responses.
> - A `HEAD` request to a send-only streaming route (matched by the same mux pattern as `GET`) gets the negotiated response headers with an implicit 200; the stream handler itself is never invoked.
> - Streaming responses are not gzip-compressed, regardless of the client's `Accept-Encoding`.
> - `max_receive_size` applies per decoded value on a streaming request body, not as a cumulative total across the whole stream; overall stream volume is controlled by the configured rate limiter instead, which charges one token per streamed message in addition to the token charged when the stream opens.
> - A successful `Send` extends the HTTP server's configured write timeout, and on a bidirectional stream a successful `Recv` extends both the read and write timeouts (and `Send` extends both too), so a slow-but-active stream is not severed by a whole-stream deadline in either direction; bound a client-side streaming call with the request context instead of the client's overall request timeout.
> - The per-message read/write timeouts follow the same `options.read_timeout`/`options.write_timeout` precedence as the server's own timeouts (see [Transport configuration (servers)](#transport-configuration-servers)), falling back to `30s` when the corresponding option is unset.
> - Streaming requests are never retried by the client's retry middleware.
> - A stream failure after the response has committed is recorded as a trace error and in the access log, then aborts the response so clients do not receive a clean but truncated stream. The upstream HTTP server RED metrics do not record aborted streams; use the access log to investigate that failure class.
> - During standard server shutdown, stream handler contexts are canceled. Handlers must return after `ctx.Done()` when waiting on an upstream source; an active `Recv` ends with the drain signal. A blocked `Send` remains subject to the configured write timeout. If the lifecycle shutdown deadline expires, the server force-closes remaining HTTP connections, so clients observe a transport error. A bidirectional HTTP/2 client may observe the forced request-body close as a stream reset and should reconnect to a non-draining server.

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

Authentication, RPC logging and streaming use only the route matched by the mux. The standard server populates `req.Pattern` before these checks. If you wire middleware directly, run `net/http/meta.NewHandler` with the same mux first. An empty pattern selects no authentication, RPC or streaming options.

For raw handlers, pass `http.WithRouteStream(direction)` to declare which bodies stream. The `http.StreamDirection` bitmask defaults to zero. Passing `http.StreamRequest` and `http.StreamResponse` in separate options has the same effect as `http.StreamBoth`, in either order.

The [REST and RPC streaming helpers](#http-streaming-ndjson) add their directions automatically. Response-only streaming keeps the usual cumulative request-body limit. Select `http.StreamRequest` only when the handler reads the request incrementally.

MVC views and redirects use `mvc.WithRouteAuth(kind, permission)`. Files and asset bundles use `mvc.WithStaticAuth(kind, permission)`. Each call uses only the first permission argument. The last authentication option replaces both the credential and the permission.

### HTTP route cache control

Use the same Cache-Control value across route types. Each registration passes the policy to the shared HTTP router.

| Route | Option |
| --- | --- |
| Raw HTTP, REST and RPC, including streams | `http.WithRouteCacheControl(value)` |
| MVC pages and fragments | `mvc.WithRouteCacheControl(value)` |
| Static files, path values and asset bundles | `mvc.WithStaticCacheControl(value)` |

The last option wins. An empty value restores the default. Session routes default to `no-store` and other routes leave the header alone. Use `private, no-store` for sensitive responses. The router applies the selected policy when it dispatches the handler, including when serving the mux directly. Handlers can override it. A permitted route rewrite uses the destination's policy.

For routes with a cache policy, the HTTP transport keeps any policy containing `no-store` and otherwise uses `no-store` until dispatch. This prevents caches from reusing sign-in redirects, authentication failures, rate limit responses and body size errors. Static file errors also use `no-store`.

MVC supplies the verified session proof in [`.CSRFToken`](tokens.md#implement-the-site-actions) only when the response includes `no-store` at render time. For example, `private, no-store` exposes the proof and `private, no-cache` leaves the field empty. Rendering keeps the selected cache policy.

Use `policy.CacheControl(req).IsNoStore()` to check the matched route's policy. In a handler, use `http.GetCacheControl(res.Header()).String()` to read the combined response value from the response writer. The `IsNoStore`, `IsNoCache`, `IsPrivate` and `IsPublic` methods recognize individual directives regardless of case or order.

### Migrating HTTP route options

Remove `transport.http.token.kind` and review every registration that relied on the transport default. Import `github.com/alexfalkowski/go-service/v4/transport/auth` for `auth.Kind`. Give each protected route a [credential and named permission](tokens.md#selecting-a-token-kind-per-http-route). For public routes, omit the option or use `auth.None` to clear an earlier requirement.

| Route | Protected | Explicitly public |
| --- | --- | --- |
| Raw HTTP, REST and RPC | `http.WithRouteAuth(kind, permission)` | `http.WithRouteAuth(auth.None)` |
| MVC views and redirects | `mvc.WithRouteAuth(kind, permission)` | `mvc.WithRouteAuth(auth.None)` |
| Static files and asset bundles | `mvc.WithStaticAuth(kind, permission)` | `mvc.WithStaticAuth(auth.None)` |

For raw HTTP streams, use `http.WithRouteStream` from `net/http` with `http.StreamRequest`, `http.StreamResponse` or `http.StreamBoth`.

Replace `transport/http/token.TokenMap` with `transport/http/token.VerifierMap` for incoming requests. Use `verifiers[auth.JWT]` to select a verifier. For outbound calls, [construct a generator for each destination](tokens.md#upgrading-go-token-constructors).

> [!IMPORTANT]
> When migrating raw handlers, register them on the injected `*http.Router` with `HandleRoute` and the appropriate `WithRoute*` options. REST, RPC and MVC register the route policy for you.

## HTTP route misses

Register [MVC status views](#http-status-views) to customize 404 and 405 responses. Matched routes keep control of their responses.

The mux sets `req.Pattern` before authentication and access control. Use `policy.IsRouteMiss(req)` after routing in place of `httpmeta.IsRouteMiss(ctx)`. It reads the current pattern. If you need the original result, save it before rewriting the request or calling `next` in middleware that permits rewrites. The server no longer stores a separate flag with `httpmeta.WithRouteMiss`.

An unknown path returns 404. For a protected RPC registered as `POST /hello`, a `GET /hello` returns 405 with `Allow: POST`, while a `POST /hello` without a valid token returns 401. A matching wildcard or catch-all route follows its registered policy.

When the server has bearer verifiers, access control or any route requiring authentication, route misses skip authentication, access control and application middleware. On a match, the server returns 403 if application middleware changes the HTTP method, `Request.Host` or escaped path before calling the next handler. For `CONNECT` requests, middleware must also preserve `Request.URL.Host` because the mux uses it to decide whether to redirect. These checks also apply to public routes and to changes within a wildcard route. Middleware can still edit the query or clear `Request.Pattern` without skipping later handlers.

Misses use the unary timeout and request body limit, even when the decoded path resembles a streaming route. Metadata parsing and [rate limits](limiter.md#per-path-quotas) can also reject the request before the mux responds.

- Register `server.Error(http.StatusNotFound, controller)` for a missing route. The transport uses `status.WriteError` and its usual `text/error` fallback.
- Register `server.Error(http.StatusMethodNotAllowed, controller)` for a known path requested with an unsupported method. The response keeps HTTP 405 and the mux's `Allow` header. The controller can read the allowed methods with `meta.Response(ctx).Header().Get("Allow")`. API clients, applications without a 405 view and failed renders keep the mux's original plain-text response.

## HTTP request logs

Server requests and standalone client calls produce their own [operation summaries](telemetry.md#operation-logs). Client calls inside a request or job contribute `http.calls` and `http.duration` to the parent summary. Transport errors and responses with status 400 or above also increment `http.errors`.

Server and standalone client records include the lowercase HTTP verb in `http.request.method` and the path in `url.path`. Ordinary HTTP request messages also use the lowercase verb. On the server, the outcome message uses the matched `http.route` when available, for example `http: get /repos/{owner}/{repo}`. For a standalone client call, the message includes the destination and request path, for example `http: get api.github.com/repos/alexfalkowski/abgleich`. The `server.address` field holds the destination hostname. Use `net/http/meta.WithURLTemplate(ctx, "/repos/{owner}/{repo}")` with the context of a single outbound call to add `url.template` and use it in the client message. The `url.path` field still carries the request path. Redirects use their own destination and path.

The HTTP RPC helpers identify calls with service-prefixed RPC paths automatically. For example, `POST /greet.v1.Greeter/SayHello` logs as `http: greet.v1.Greeter/SayHello` with `service=greet.v1.Greeter` and `method=SayHello`. Custom registrations and clients can use `net/http.WithRouteRPC()` and `net/http/meta.WithRPCMethod(ctx, "/greet.v1.Greeter/SayHello")`. On outbound RPC calls, an explicit RPC method takes precedence over a URL template. The client infers the method from the path only when neither hint is supplied. For REST and MVC log filters that previously used `service` and `method`, use `http.request.method` with `http.route` on the server or with `server.address` and `url.template` or `url.path` on the client.

## HTTP MVC with HTMX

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

Pass an `mvc.Action` to `Route`, `Get`, `Post`, `Put`, `Patch`, or `Delete`. Put the controller function in `Handle`. It can return a view and model alongside an error so `OnFailure` can reuse them. For an `mvc.Action[M]`, the failure handler receives `mvc.Failure[M]` and returns a view and a client-safe `*mvc.Error[M]`. MVC sends `Error.Code` as the HTTP status and lets the template display `.Error.Code` and `.Error.Message` alongside its page model. `.Error` is nil on success.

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

`OnFailure` can select different views for different errors and set response headers through `net/http/meta`. If the handler is omitted or returns a nil view or error response, MVC tries the [registered status view](#http-status-views) for the mapped code. Without a matching view, it sends that status with an empty body. MVC clears the controller's `Content-Length` before invoking `OnFailure` and clears any pending length when sending an empty error response.

MVC checks the request context at render entry. A request deadline takes precedence over a successful result or an unrelated controller error. An error handler can render its selected view with the original request metadata and language preferences. A canceled request receives an empty 499. If you set `options.write_timeout`, allow enough time for the controller to finish and the page to reach the client.

To migrate from `OnError`, use `OnFailure` and replace the `err` parameter with `mvc.Failure[M]`. Read the error from `failure.Err`. Replace references to `mvc.ErrorHandler[M]` with `mvc.FailureHandler[M]`. Templates that used `mvcModelError` for action failures should display `.Error.Message`. MVC records raw errors in request diagnostics.

### HTTP status views

Register a controller on the application's `*mvc.Server` during route setup. The standard HTTP transport installs the hook before middleware runs. For example, the limiter can send a localized 429 even when the route controller never runs. The application owns the templates, translations and choice of layout. Provide a [catalog](#http-mvc-localization) with a `slow_down` key, such as `slow_down: Please wait` in `active.en.yaml` and `slow_down: Bitte warten` in `active.de.yaml`.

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

For sites that use PUT for in-page updates, select the fragment with `mvc.IsPut(ctx)`. Add fields to `RateLimitPage` if the layout needs site metadata. The controller can set headers and should leave all writes to MVC. Middleware rejections use the context available at the point of rejection. For example, a language override installed after the limiter cannot affect a 429. The request's `Accept-Language` still applies. If middleware rejects a request before body validation, the error controller can read the URL and headers through `meta.Request(ctx)`. Its body is empty.

- `Server.Error` accepts codes 400 through 599. The last registration for a code wins. An action's `OnFailure` has priority. Canceled actions retain their empty 499 response.
- Requests must list `text/html` as a media type in an `Accept` header or send `HX-Request: true`. Responses for registered codes vary on both headers. Other clients and unregistered codes keep the usual response from the mux, `status.WriteError` or the action.
- MVC preserves the status and headers such as `Retry-After`, `RateLimit` and `RateLimit-Policy`. The template sees the status, a safe default `.Error.Message` and the application model. The original cause stays in request diagnostics. A missing view or template failure leaves the original fallback available without sending a partial page. A failed localized view keeps `Vary: Accept-Language` on the fallback.
- MVC handles [mux-generated errors](#http-route-misses) and calls to `status.WriteError` before the response is committed. If the request ends before MVC commits a mux error view, cancellation produces an empty 499 and an expired deadline produces an empty 504.
- Successful responses and direct `WriteHeader` calls pass through unchanged.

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

Use `assets/scripts/site.js` as the conventional main JavaScript entry point. Declare the filesystem path explicitly. MVC uses that path independently of `env.Name`, `SERVICE_NAME`, and the executable name. Use `//go:embed` to include the entry point and its modules. Load the resulting in-memory IIFE bundle with a regular `<script>` tag. Each input is an ES module, and the classic script runs in strict mode. Static imports and literal dynamic imports such as `import("./labels.js")` resolve relative to the importing file within the supplied filesystem. Module paths that require a runtime lookup, import attributes, and legacy import assertions fail startup. Using `import.meta` also fails startup because classic scripts have no module URL. For additional bundles, add one asset per entry point with a distinct `Name`. CSS-only apps can declare just their stylesheets.

If your app uses positional `mvc.Asset` literals, switch to keyed fields when upgrading. For example, replace `mvc.Asset{"logs.css", "static/logs.css", ""}` with `mvc.Asset{Name: "logs.css", File: "static/logs.css"}`.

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

Each URL has the form `/assets/site.js?v=<sha256>`. MVC hashes the final bytes during construction and serves those bytes from memory. Requests without `v` serve the current asset. If supplied, `v` must appear once and match the served bytes. A malformed query or version mismatch returns `404` with `Cache-Control: no-store`. Pass `mvc.WithStaticCacheControl` to `mvc.NewAssets` to set the [route policy](#http-route-cache-control). Invalid versions always override that policy with `no-store`.

A missing file, manifest error, or JavaScript build error fails construction with the asset name. An unknown name passed to `assetURL` fails view rendering.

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

`inlineCSS` returns the same CSS bytes that MVC prepares and fingerprints at startup. Rendering looks up the registered name in memory. The asset URL, cache headers, and rate limits stay the same. Avoid `@import` and external `url(...)` references if the page must work without additional requests.

Use only trusted, application-owned CSS. MVC inserts the content as `html/template.CSS` without sanitizing it. The name must identify a registered `.css` asset declared with `File` or `Manifest`. Unknown names, other asset types, JavaScript entry points, and content containing `</style` in any letter case fail view rendering.

## HTTP MVC localization

See [Localization (i18n)](i18n.md) for message files and how to share a catalog across views, workers and CLI commands.

Provide a `*i18n.Catalog` in your service module alongside your `io.FS` and `*mvc.Layout` providers. MVC uses the injected catalog automatically. No top-level configuration block is required.

Templates receive `.Localizer` alongside `.Model` and `.Meta`:

```gotemplate
<html lang="{{ .Localizer.Tag }}">
<h1>{{ .Localizer.Text "page_title" }}</h1>
<p>{{ .Localizer.Message "greeting" .Model }}</p>
<p>{{ .Localizer.Plural "tasks" .Model.Count nil }}</p>
```

`Message` receives the model for named variables. `Plural` selects the language's CLDR plural form; with nil data its count is available as `.PluralCount`. Pass a model instead of nil when a pluralized message needs additional variables. Translations are plain text and retain `html/template` escaping; keep HTML markup in the view. Missing translations use the default-language message. Missing keys, missing map variables, invalid plural counts, and execution errors fail rendering without committing a partial response body.

Each render selects a supported language from an explicit `mvc.WithLanguage(ctx, preference)`, then the request's `Accept-Language`, then the catalog default. Install the derived context in middleware before the MVC handler runs, or pass it directly to `View.Render`. The application owns URL, cookie, and user-profile preferences; MVC does not read them automatically. Invalid preferences are ignored. Full, partial, controller-error, and not-found views all receive the localizer.

Localized renders add `Vary: Accept-Language` and set `Content-Language` to the selected catalog language; individual missing translations may still use the default language. Add an appropriate cache policy, such as `Cache-Control: private`, when selection depends on user-specific preferences. Applications without a catalog retain existing behavior and have a nil `.Localizer`.

Load catalogs once during startup; there is no runtime mutation or hot reload. Applications maintain the source catalog for keys used in templates: `goi18n extract` scans Go message definitions and does not extract HTML template keys. Localization does not choose timezones, currencies, or date formats.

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

Use [source strings](configuration.md#source-strings) for the certificate, private key and CA on each listener.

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

Set `ca` on server TLS config to require and verify client certificates for mTLS. Set `ca` on client TLS config to verify server certificates issued by the same local or private CA. `server_name` is only needed on clients when the dial address differs from the certificate DNS name.

Server-side TLS requires a complete `cert` and `key` pair whenever TLS material is configured. `ca` enables client-certificate verification for mTLS, but a CA-only server TLS config fails startup.

Runtime servers require TLS 1.3 or newer on inbound handshakes; clients keep a TLS 1.2 floor so outbound calls stay interoperable with TLS-1.2-only endpoints.

gRPC clients use insecure transport credentials when TLS is not configured. That default is intended for local or platform-secured traffic; configure client TLS for calls outside that trusted boundary.

`module.Server` loads the certificates for enabled servers. Both `module.Server` and `module.Client` support `file:` sources for outbound HTTP client TLS.

## Forwarded IPs and reflection

> [!WARNING]
> HTTP and gRPC metadata extraction intentionally trusts common forwarded IP headers/metadata such as `X-Forwarded-For`, `X-Real-IP`, `CF-Connecting-IP`, and `True-Client-IP`. Services that rely on extracted IPs for logging, policy, or rate limiting should only receive traffic through trusted edge infrastructure that strips or overwrites client-supplied forwarding headers.

> [!WARNING]
> gRPC server reflection is always enabled. Restrict access with bind addresses, TLS client authentication, ingress policy, firewall rules or service-mesh authorization if the service should only be discoverable internally.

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

Your provider must apply these settings to its downstream client. The HTTP and gRPC `WithClientBreaker` options each take a transport-specific breaker configuration. Omit the `breaker` block to disable the breaker.

`max_requests` controls half-open probe concurrency. `interval` controls the closed-state count reset window. `timeout` controls how long the breaker stays open before allowing half-open probes. `consecutive_failures` controls when the breaker opens. Zero values keep the package defaults.

Instead of (or alongside) `consecutive_failures`, `failure_ratio` and `min_requests` open the breaker on a sustained error rate rather than an unbroken run of failures:

```yaml
feature:
  endpoint: localhost:9000
  breaker:
    failure_ratio: 0.5
    min_requests: 10
```

`failure_ratio` is the fraction of failed requests (0 < r <= 1) within the current `interval` that opens the breaker, evaluated only once `min_requests` requests have been observed. When `failure_ratio` is set, it takes precedence over `consecutive_failures`.

HTTP `StatusCodes` and gRPC `Codes` are optional replacement lists for failure classification. When omitted, the default lists above apply. When set, only the configured values count as breaker failures, so include the defaults as well when extending rather than replacing default behavior.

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

Your provider must apply these settings to its downstream client. The HTTP and gRPC `WithClientRetry` options each take a transport-specific retry configuration. Omit the `retry` block to disable retries.

`attempts` is the total number of attempts, including the initial call. A value of `0` or `1` means no retry beyond the first attempt; values above `10` are rejected during config validation. `backoff` is the base delay between retry attempts.

The `constant` strategy reuses the base delay for every wait. The `exponential` strategy starts at the base delay and doubles it on each retry. The `fibonacci` strategy uses base multiples of 1, 1, 2, 3, 5, and so on. An unset `strategy` uses `constant`. All strategies apply jitter, and config validation rejects unsupported values.

`timeout` is transport-specific. gRPC unary retries apply it per attempt, so total elapsed time can include multiple attempt timeouts plus backoff unless the caller context ends first. HTTP retries do not create a retry-owned per-attempt timeout; bound outbound HTTP calls with the request context or `http.Client.Timeout`.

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

HTTP `StatusCodes` and gRPC `Codes` are optional replacement lists for failure classification. When omitted, the default lists below apply. When set, only the configured values are retryable, so include the defaults as well when extending rather than replacing default behavior. HTTP values must be 4xx or 5xx status codes. gRPC values must be non-OK `codes.Code` values.

Default retry policy is intentionally conservative:

- HTTP retries side-effect-safe methods (`GET`, `HEAD`, `OPTIONS`) or requests with a `Request-Id`.
- HTTP retries response/status failures only for `429 Too Many Requests` and `503 Service Unavailable`, plus selected transport errors classified by `retryablehttp.DefaultRetryPolicy`.
- gRPC retries AIP-style read methods named `Get*` or `List*`, or calls with a `Request-Id`.
- gRPC retries only `Unavailable` by default.

HTTP retryable responses with a valid `Retry-After` delay greater than the minimum jittered backoff suppress another attempt and return the current response. gRPC retryable status errors with `google.rpc RetryInfo.retry_delay` use the same suppression policy.

`Request-Id` identifies the logical request, not an individual wire attempt. Services that allow retried writes should treat it as the idempotency key and deduplicate repeated attempts when duplicate processing would be unsafe.
