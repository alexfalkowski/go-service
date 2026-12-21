package meta

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/net"
	"github.com/alexfalkowski/go-service/v3/net/header"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry/attributes"
)

// NewHandler constructs server-side metadata middleware for HTTP requests.
//
// The returned handler extracts request metadata into the request context and sets standard response headers.
// It is designed to be used early in the server middleware chain so downstream middleware and handlers can
// rely on a populated context (for example, logging, auth, rate limiting, and tracing). When mux is non-nil,
// the handler uses it to resolve the matched route pattern before downstream middleware runs.
func NewHandler(userAgent env.UserAgent, version env.Version, generator id.Generator, mux *http.ServeMux, limit meta.Limit) *Handler {
	return &Handler{userAgent: userAgent, serviceVersion: version.String(), generator: generator, mux: mux, limit: limit}
}

// Handler extracts request metadata and stores it in the request context.
//
// Extracted metadata includes transport, user agent, request id, ignored service-method, client IP address
// (and its source kind), ignored geolocation, and ignored Authorization token value (when present and
// parseable).
type Handler struct {
	generator      id.Generator
	mux            *http.ServeMux
	userAgent      env.UserAgent
	serviceVersion string
	limit          meta.Limit
}

// ServeHTTP extracts metadata from req and stores it in the request context.
//
// Response headers:
//   - "Service-Version" is set to the configured service version.
//   - "Request-Id" is set to the resolved request id.
//
// Context population:
//
// The handler populates the request context with:
//   - transport ("http", stored as ignored)
//   - user agent (from context, request header, or default userAgent parameter)
//   - request id (from context, request header, or generated via generator)
//   - service-method (from the matched request pattern, or URL path before routing; stored as ignored)
//   - route miss ([IsRouteMiss] is true only when a mux was supplied and no pattern matched)
//   - client IP address and IP address kind (derived from forwarded headers or RemoteAddr)
//   - geolocation (from "Geolocation" header, stored as ignored)
//   - authorization value (derived from the "Authorization" header, when present)
//
// Error handling:
//
// If the Authorization header is present but cannot be parsed (unsupported scheme or invalid format),
// it writes an HTTP 400 error response and does not call next.
func (h *Handler) ServeHTTP(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	ctx := req.Context()
	userAgent := serverUserAgent(ctx, req, h.userAgent)

	requestID := serverRequestID(ctx, h.generator, req)
	serverSetResponseHeaders(res.Header(), h.serviceVersion, requestID.Value())

	kind, ip := serverIP(req)
	geolocation := serverGeolocation(req)

	auth, err := serverAuthorization(req)
	if err != nil {
		_ = status.WriteError(ctx, res, status.BadRequestError(err))
		return
	}

	method := serverServiceMethod(h.mux, req)
	ctx = WithRouteMiss(ctx, h.mux != nil && strings.IsEmpty(req.Pattern))
	ctx = meta.WithAttributes(ctx,
		meta.WithTransport(meta.Ignored("http")),
		meta.WithUserAgent(userAgent),
		meta.WithRequestID(requestID),
		meta.WithServiceMethod(method),
		meta.WithIPAddr(ip),
		meta.WithIPAddrKind(kind),
		meta.WithGeolocation(geolocation),
		meta.WithAuthorization(auth),
	)
	h.stampSpan(ctx)

	next(res, req.WithContext(ctx))
}

// stampSpan copies the request metadata in ctx onto the active span so the
// server/root span carries the same request/service context as the logs.
//
// The tracer's metadata span processor cannot cover the server span, because
// its context has no metadata yet when the span starts; child spans (database,
// cache, ...) are stamped by that processor instead.
func (h *Handler) stampSpan(ctx context.Context) {
	attributes.Record(ctx, attributes.Strings(meta.Attributes(ctx, h.limit))...)
}

func serverSetResponseHeaders(header http.Header, serviceVersion, requestID string) {
	// Clip caps each header at one element so later appends allocate instead of
	// overwriting the neighboring value in this backing array.
	values := [...]string{serviceVersion, requestID}
	header["Service-Version"] = slices.Clip(values[0:1])
	header["Request-Id"] = slices.Clip(values[1:2])
}

func serverUserAgent(ctx context.Context, req *http.Request, userAgent env.UserAgent) meta.Value {
	if ua := meta.UserAgent(ctx); !ua.IsEmpty() {
		return ua
	}

	if ua := req.Header.Get("User-Agent"); !strings.IsEmpty(ua) {
		return meta.String(ua)
	}

	return meta.String(userAgent.String())
}

func serverRequestID(ctx context.Context, generator id.Generator, req *http.Request) meta.Value {
	if id := meta.RequestID(ctx); !id.IsEmpty() {
		return id
	}

	if id := req.Header.Get("Request-Id"); !strings.IsEmpty(id) {
		return meta.String(id)
	}

	return meta.String(generator.Generate())
}

func serverServiceMethod(mux *http.ServeMux, req *http.Request) meta.Value {
	if !strings.IsEmpty(req.Pattern) {
		return meta.Ignored(req.Pattern)
	}

	if mux != nil {
		if _, pattern := mux.Handler(req); !strings.IsEmpty(pattern) {
			req.Pattern = pattern
			return meta.Ignored(pattern)
		}
	}

	return meta.Ignored(req.URL.Path)
}

func serverIP(req *http.Request) (meta.Value, meta.Value) {
	for _, h := range header.ForwardedIPs {
		if ip := req.Header.Get(h.HTTP); !strings.IsEmpty(ip) {
			ip, _, _ := strings.Cut(ip, ",")
			ip = strings.TrimSpace(ip)

			return meta.String(h.GRPC), meta.String(ip)
		}
	}

	remoteKind := meta.String("remote")
	addr := req.RemoteAddr

	return remoteKind, meta.String(net.Host(addr))
}

func serverAuthorization(req *http.Request) (meta.Value, error) {
	a := req.Header.Get("Authorization")
	if strings.IsEmpty(a) {
		return meta.Blank(), nil
	}

	value, err := header.ParseBearer(a)
	if err != nil {
		return meta.Blank(), err
	}

	return meta.Ignored(value), nil
}

func serverGeolocation(req *http.Request) meta.Value {
	return meta.Ignored(req.Header.Get("Geolocation"))
}
