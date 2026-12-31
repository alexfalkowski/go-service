package http

import (
	"github.com/alexfalkowski/go-service/v4/net/url"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
)

// StreamDirection is a bitmask of the HTTP bodies streamed by a route.
// The zero value enables neither direction.
type StreamDirection uint8

// StreamRequest marks the request body for incremental reading.
const StreamRequest = StreamDirection(routeStreamRequest)

// StreamResponse marks the response body for incremental writing.
const StreamResponse = StreamDirection(routeStreamResponse)

// StreamBoth marks both the request and response bodies for streaming.
const StreamBoth = StreamRequest | StreamResponse

// RouteOption configures an HTTP route.
type RouteOption interface {
	apply(opts *routeOptions)
}

type routeOptions struct {
	sessionRedirect string
	cacheControl    CacheControl
	auth            auth.Policy
	flags           routeFlags
}

type routeFlags uint8

const (
	routeStreamRequest routeFlags = 1 << iota
	routeStreamResponse
	routeOperation
	routeRPC
)

func (f routeFlags) apply(options *routeOptions) {
	options.flags |= f
}

func (f routeFlags) has(flag routeFlags) bool {
	return f&flag != 0
}

type routeOptionFunc func(*routeOptions)

func (f routeOptionFunc) apply(o *routeOptions) {
	f(o)
}

// WithRouteOperation marks a route as a service-owned operation path, for infrastructure endpoints such
// as the health and metrics routes registered by transport/http/health and transport/http/telemetry/metrics.
//
// Operation matching is path-only so method mismatches can reach the mux and receive normal method handling.
// Registering "GET /admin" as an operation also marks "POST /admin" unless that route explicitly
// requires authentication. If the same registration requires authentication, the router ignores
// [WithRouteOperation] regardless of option order and leaves other methods unchanged.
//
// Supported middleware treats an operation route as exempt from transport authentication, access control,
// and rate limiting. Operation routes skip server request logs, spans, and metrics.
// Use [WithRouteAuth] with [auth.None] to retain rate limiting and normal outcome logging.
func WithRouteOperation() RouteOption {
	return routeOperation
}

// WithRouteAuth sets the authentication policy for a route. The last value wins.
// Authentication is opt-in. Omitting this option or selecting [auth.None] skips verification
// and access control. A configured verifier alone does not protect the route.
// A required credential takes precedence over [WithRouteOperation] in either order.
// The standard HTTP transport rejects unsupported kinds with HTTP 401.
// Only the first permission is used. Omit it for [auth.None].
// Without a nonblank permission, the HTTP transport denies access to a protected route.
func WithRouteAuth(kind auth.Kind, permissions ...string) RouteOption {
	policy := auth.NewPolicy(kind, permissions...)
	return routeOptionFunc(func(options *routeOptions) {
		options.auth = policy
	})
}

// WithRouteSessionRedirect selects a public GET route for unauthenticated session requests.
// A destination rejected by [url.IsLocalPath] disables redirection and keeps the 401 response.
// Other authentication kinds ignore this option.
func WithRouteSessionRedirect(destination string) RouteOption {
	if !url.IsLocalPath(destination) {
		destination = strings.Empty
	}

	return routeOptionFunc(func(options *routeOptions) {
		options.sessionRedirect = destination
	})
}

// WithRouteCacheControl sets Cache-Control before the route handler runs.
// For a non-empty policy, the HTTP transport preserves no-store directives and
// otherwise uses no-store until dispatch so early responses cannot be reused.
// The last value wins. An empty value restores the route default.
func WithRouteCacheControl(value string) RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.cacheControl = CacheControl(value)
	})
}

// WithRouteRPC marks a route as RPC for HTTP logging. RPC server helpers set this automatically.
func WithRouteRPC() RouteOption {
	return routeRPC
}

// WithRouteStream adds a streaming direction to the route.
// Combining [StreamRequest] and [StreamResponse] in either order is equivalent to [StreamBoth].
// REST and RPC streaming helpers add their own directions automatically.
func WithRouteStream(direction StreamDirection) RouteOption {
	// StreamDirection must never enable other route flags.
	return routeFlags(direction & StreamBoth)
}

func options(opts ...RouteOption) *routeOptions {
	options := &routeOptions{}
	for _, opt := range opts {
		opt.apply(options)
	}

	if options.auth.Kind == auth.Session && options.cacheControl.IsEmpty() {
		options.cacheControl = CacheControlNoStore
	}
	return options
}

// NewRoutePolicy constructs an empty route policy registry.
func NewRoutePolicy() *RoutePolicy {
	return &RoutePolicy{
		operations: map[string]struct{}{},
		routes:     map[string]routeOptions{},
	}
}

// RoutePolicy stores route policy used by HTTP transport middleware.
//
// Register routes during startup. Authentication, RPC logging and streaming
// use the mux pattern in req.Pattern. The standard server resolves it before
// these checks. Operation exemptions also apply across methods on the same path.
type RoutePolicy struct {
	operations     map[string]struct{}
	routes         map[string]routeOptions
	hasTokenRoutes bool
}

// IsRouteMiss reports whether the mux found no matching pattern for req.
// The standard HTTP server resolves req.Pattern before running route middleware.
func (r *RoutePolicy) IsRouteMiss(req *Request) bool {
	return strings.IsEmpty(req.Pattern)
}

// IsRPC reports whether req matches a route registered with [WithRouteRPC].
func (r *RoutePolicy) IsRPC(req *Request) bool {
	return r.routes[req.Pattern].flags.has(routeRPC)
}

// IsOperation reports whether req targets a registered operation path.
func (r *RoutePolicy) IsOperation(req *Request) bool {
	if !r.IsRouteMiss(req) {
		// An operation on another method can overlap a protected route.
		if !r.IsUnauthenticated(req) {
			return false
		}
		if _, ok := r.operations[routePatternPath(req.Pattern)]; ok {
			return true
		}
	}

	// An encoded slash belongs to one segment, but URL.Path loses that distinction.
	if strings.Contains(strings.ToLower(req.URL.RawPath), "%2f") {
		return false
	}

	_, ok := r.operations[req.URL.Path]
	return ok
}

// HasTokenRoutes reports whether any route explicitly requires authentication, including session authentication.
func (r *RoutePolicy) HasTokenRoutes() bool {
	return r.hasTokenRoutes
}

// AuthKind returns the authentication policy for the matched route.
// An empty req.Pattern or a route without an explicit policy returns [auth.None].
func (r *RoutePolicy) AuthKind(req *Request) auth.Kind {
	return r.routes[req.Pattern].auth.Kind
}

// Permission returns the named permission for the matched route, or an empty string for public routes.
func (r *RoutePolicy) Permission(req *Request) string {
	return r.routes[req.Pattern].auth.Permission
}

// SessionRedirect returns the matched session route's destination if a GET on
// the same host would reach a registered public route. Otherwise it returns an empty string.
func (r *RoutePolicy) SessionRedirect(req *Request, mux *ServeMux) string {
	route := r.routes[req.Pattern]
	if route.auth.Kind != auth.Session || strings.IsEmpty(route.sessionRedirect) {
		return strings.Empty
	}

	if !r.hasPublicGET(mux, req.Host, route.sessionRedirect) {
		return strings.Empty
	}

	return route.sessionRedirect
}

// CacheControl returns the matched route's cache policy. Session routes default
// to no-store. Other routes leave the header unchanged by default.
func (r *RoutePolicy) CacheControl(req *Request) CacheControl {
	return r.routes[req.Pattern].cacheControl
}

// IsUnauthenticated reports whether req targets a public route, including routes with no auth option.
func (r *RoutePolicy) IsUnauthenticated(req *Request) bool {
	return r.AuthKind(req) == auth.None
}

// IsRequestStreaming reports whether the route streams the request body.
func (r *RoutePolicy) IsRequestStreaming(req *Request) bool {
	return r.routes[req.Pattern].flags.has(routeStreamRequest)
}

// IsResponseStreaming reports whether the route streams the response body.
func (r *RoutePolicy) IsResponseStreaming(req *Request) bool {
	return r.routes[req.Pattern].flags.has(routeStreamResponse)
}

func (r *RoutePolicy) hasPublicGET(mux *ServeMux, host, path string) bool {
	_, pattern := mux.Handler(&Request{Method: MethodGet, Host: host, URL: &url.URL{Path: path}})
	route, ok := r.routes[pattern]
	return ok && route.auth.Kind == auth.None
}

// NewRouter constructs a Router backed by mux and routePolicy.
func NewRouter(mux *ServeMux, routePolicy *RoutePolicy) *Router {
	return &Router{mux: mux, routePolicy: routePolicy}
}

// Router registers HTTP handlers and their route policy on a mux.
type Router struct {
	mux         *ServeMux
	routePolicy *RoutePolicy
}

// HandleRoute applies options to the route policy and registers handler for pattern on the Router's mux.
// The route is public unless [WithRouteAuth] requires a credential.
func (r *Router) HandleRoute(pattern string, handler Handler, opts ...RouteOption) {
	options := options(opts...)

	r.mux.Handle(pattern, options.cacheControl.handler(handler))
	if options.auth.Kind != auth.None {
		r.routePolicy.hasTokenRoutes = true
	} else if options.flags.has(routeOperation) {
		r.routePolicy.operations[routePatternPath(pattern)] = struct{}{}
	}
	r.routePolicy.routes[pattern] = *options
}

func routePatternPath(pattern string) string {
	return strings.CutAfter(pattern, strings.Space)
}
