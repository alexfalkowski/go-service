package http

import (
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
)

// StreamDirection is a bitmask of the HTTP bodies streamed by a route.
// The zero value enables neither direction.
type StreamDirection uint8

// StreamRequest marks the request body for incremental reading.
const StreamRequest StreamDirection = 1

// StreamResponse marks the response body for incremental writing.
const StreamResponse StreamDirection = 2

// StreamBoth marks both the request and response bodies for streaming.
const StreamBoth = StreamRequest | StreamResponse

// RouteOption configures an HTTP route.
type RouteOption interface {
	apply(opts *routeOptions)
}

type routeOptions struct {
	auth      auth.Kind
	stream    StreamDirection
	operation bool
	rpc       bool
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
	return routeOptionFunc(func(options *routeOptions) {
		options.operation = true
	})
}

// WithRouteAuth sets the authentication policy for a route. The last value wins.
// Authentication is opt-in. Omitting this option or selecting [auth.None] skips verification
// and access control. A configured verifier alone does not protect the route.
// A required credential takes precedence over [WithRouteOperation] in either order.
// The standard HTTP transport rejects unsupported kinds with HTTP 401.
func WithRouteAuth(kind auth.Kind) RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.auth = kind
	})
}

// WithRouteRPC marks a route as RPC for HTTP logging. RPC server helpers set this automatically.
func WithRouteRPC() RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.rpc = true
	})
}

// WithRouteStream adds a streaming direction to the route.
// Combining [StreamRequest] and [StreamResponse] in either order is equivalent to [StreamBoth].
// REST and RPC streaming helpers add their own directions automatically.
func WithRouteStream(direction StreamDirection) RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.stream |= direction
	})
}

func options(opts ...RouteOption) *routeOptions {
	options := &routeOptions{}
	for _, opt := range opts {
		opt.apply(options)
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

// IsRPC reports whether req matches a route registered with [WithRouteRPC].
func (r *RoutePolicy) IsRPC(req *Request) bool {
	return r.routes[req.Pattern].rpc
}

// IsOperation reports whether req targets a registered operation path.
func (r *RoutePolicy) IsOperation(req *Request) bool {
	if !strings.IsEmpty(req.Pattern) {
		// An operation on another method can overlap a protected route.
		if r.routes[req.Pattern].auth != auth.None {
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
	return r.routes[req.Pattern].auth
}

// IsUnauthenticated reports whether req targets a public route, including routes with no auth option.
func (r *RoutePolicy) IsUnauthenticated(req *Request) bool {
	return r.AuthKind(req) == auth.None
}

// IsRequestStreaming reports whether the route streams the request body.
func (r *RoutePolicy) IsRequestStreaming(req *Request) bool {
	return r.routes[req.Pattern].stream&StreamRequest != 0
}

// IsResponseStreaming reports whether the route streams the response body.
func (r *RoutePolicy) IsResponseStreaming(req *Request) bool {
	return r.routes[req.Pattern].stream&StreamResponse != 0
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

	r.mux.Handle(pattern, handler)
	if options.auth != auth.None {
		r.routePolicy.hasTokenRoutes = true
	} else if options.operation {
		r.routePolicy.operations[routePatternPath(pattern)] = struct{}{}
	}
	r.routePolicy.routes[pattern] = *options
}

func routePatternPath(pattern string) string {
	return strings.CutAfter(pattern, strings.Space)
}
