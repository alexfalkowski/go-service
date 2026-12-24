package http

import "github.com/alexfalkowski/go-service/v3/strings"

// AuthKind selects the authentication policy for an HTTP route.
type AuthKind uint8

// AuthDefault inherits the transport's configured authentication and access policy.
const AuthDefault AuthKind = 0

// AuthNone bypasses transport token verification and access control.
const AuthNone AuthKind = 1

// AuthOpaque requires an opaque bearer token and a Casbin grant.
const AuthOpaque AuthKind = 2

// AuthJWT requires a JWT bearer token and a Casbin grant.
const AuthJWT AuthKind = 3

// AuthPaseto requires a PASETO bearer token and a Casbin grant.
const AuthPaseto AuthKind = 4

// IsTokenRequired reports whether the route explicitly requires a token.
// Only [AuthDefault] and [AuthNone] return false.
func (k AuthKind) IsTokenRequired() bool {
	switch k {
	case AuthDefault, AuthNone:
		return false
	default:
		return true
	}
}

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
	auth      AuthKind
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
// Supported middleware treats an operation route as exempt from transport token verification, access control,
// and rate limiting. Operation routes skip server request logs, spans, and metrics.
// Use [WithRouteAuth] with [AuthNone] to retain rate limiting and normal outcome logging.
func WithRouteOperation() RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.operation = true
	})
}

// WithRouteAuth sets the authentication policy for a route. The last value wins.
// [AuthDefault] restores the transport default. [AuthNone] bypasses token verification
// and access control, so use it only when another boundary protects the route.
// A required token takes precedence over [WithRouteOperation] in either order.
// The standard HTTP transport rejects unsupported kinds with HTTP 401.
func WithRouteAuth(kind AuthKind) RouteOption {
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
// Route registration code records policy here so middleware can make exact route decisions without
// inferring intent from path substrings. RoutePolicy is intended to be populated during startup before serving
// requests.
type RoutePolicy struct {
	operations     map[string]struct{}
	routes         map[string]routeOptions
	hasTokenRoutes bool
}

// IsRPC reports whether req matches a route registered with [WithRouteRPC].
func (r *RoutePolicy) IsRPC(req *Request) bool {
	if !strings.IsEmpty(req.Pattern) {
		return r.routes[req.Pattern].rpc
	}

	return r.routes[routeRequestPattern(req)].rpc || r.routes[req.URL.Path].rpc
}

// IsOperation reports whether req targets a registered operation path.
func (r *RoutePolicy) IsOperation(req *Request) bool {
	if !strings.IsEmpty(req.Pattern) {
		// An operation on another method can overlap a protected route.
		if r.routes[req.Pattern].auth.IsTokenRequired() {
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

// HasTokenRoutes reports whether any route explicitly requires token verification,
// even when the server has no default verifier.
func (r *RoutePolicy) HasTokenRoutes() bool {
	return r.hasTokenRoutes
}

// AuthKind returns the authentication policy for the matched route.
// Routes without an explicit policy inherit [AuthDefault].
func (r *RoutePolicy) AuthKind(req *Request) AuthKind {
	if !strings.IsEmpty(req.Pattern) {
		return r.routes[req.Pattern].auth
	}

	if kind := r.routes[routeRequestPattern(req)].auth; kind != AuthDefault {
		return kind
	}

	return r.routes[req.URL.Path].auth
}

// IsUnauthenticated reports whether req targets a route registered with [AuthNone].
func (r *RoutePolicy) IsUnauthenticated(req *Request) bool {
	return r.AuthKind(req) == AuthNone
}

// IsRequestStreaming reports whether the route streams the request body.
func (r *RoutePolicy) IsRequestStreaming(req *Request) bool {
	return r.streamDirection(req)&StreamRequest != 0
}

// IsResponseStreaming reports whether the route streams the response body.
func (r *RoutePolicy) IsResponseStreaming(req *Request) bool {
	return r.streamDirection(req)&StreamResponse != 0
}

func (r *RoutePolicy) streamDirection(req *Request) StreamDirection {
	if !strings.IsEmpty(req.Pattern) {
		return r.routes[req.Pattern].stream
	}

	return r.routes[routeRequestPattern(req)].stream | r.routes[req.URL.Path].stream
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
func (r *Router) HandleRoute(pattern string, handler Handler, opts ...RouteOption) {
	options := options(opts...)

	r.mux.Handle(pattern, handler)
	if options.auth.IsTokenRequired() {
		r.routePolicy.hasTokenRoutes = true
	} else if options.operation {
		r.routePolicy.operations[routePatternPath(pattern)] = struct{}{}
	}
	if len(opts) > 0 {
		r.routePolicy.routes[pattern] = *options
	}
}

func routePatternPath(pattern string) string {
	return strings.CutAfter(pattern, strings.Space)
}

func routeRequestPattern(req *Request) string {
	return strings.Join(strings.Space, req.Method, req.URL.Path)
}
