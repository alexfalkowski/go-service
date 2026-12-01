package http

import "github.com/alexfalkowski/go-service/v3/strings"

// RouteOption configures an HTTP route.
type RouteOption interface {
	apply(opts *routeOptions)
}

type routeOptions struct {
	operation         bool
	rpc               bool
	unauthenticated   bool
	requestStreaming  bool
	responseStreaming bool
}

type routeOptionFunc func(*routeOptions)

func (f routeOptionFunc) apply(o *routeOptions) {
	f(o)
}

// WithRouteOperation marks a route as a service-owned operation path, for infrastructure endpoints such
// as the health and metrics routes registered by transport/http/health and transport/http/telemetry/metrics.
//
// Operation matching is path-only so method mismatches can reach the mux and receive normal method handling.
// Registration therefore marks the pattern's path for every method: registering "GET /admin" as an operation
// also marks a "POST /admin" registered by a separate HandleRoute call without this option.
//
// Supported middleware treats an operation route as exempt from transport token verification, access control,
// and rate limiting. Operation routes skip server request logs, spans, and metrics.
// WithRouteUnauthenticated instead bypasses transport token verification and access control while retaining
// rate limiting and normal outcome logging; use it only when another boundary protects the route.
func WithRouteOperation() RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.operation = true
	})
}

// WithRouteUnauthenticated marks a route to bypass transport token verification and access control.
//
// It retains rate limiting and normal outcome logging, so use it only when another boundary protects the route.
func WithRouteUnauthenticated() RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.unauthenticated = true
	})
}

// WithRouteRPC marks a route as RPC for HTTP logging. RPC server helpers set this automatically.
func WithRouteRPC() RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.rpc = true
	})
}

// WithRouteRequestStreaming marks a route whose request body is streamed incrementally rather than buffered whole.
func WithRouteRequestStreaming() RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.requestStreaming = true
	})
}

// WithRouteResponseStreaming marks a route whose response body is streamed incrementally rather than buffered whole.
func WithRouteResponseStreaming() RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.responseStreaming = true
	})
}

// WithRouteStreaming marks a route whose request and response bodies are streamed incrementally rather than buffered whole.
func WithRouteStreaming() RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.requestStreaming = true
		options.responseStreaming = true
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
		routes:     map[string]routePolicy{},
	}
}

// RoutePolicy stores route policy used by HTTP transport middleware.
//
// Route registration code records policy here so middleware can make exact route decisions without
// inferring intent from path substrings. RoutePolicy is intended to be populated during startup before serving
// requests.
type RoutePolicy struct {
	operations map[string]struct{}
	routes     map[string]routePolicy
}

type routePolicy struct {
	rpc               bool
	unauthenticated   bool
	requestStreaming  bool
	responseStreaming bool
}

// IsRPC reports whether req matches a route registered with [WithRouteRPC].
func (r *RoutePolicy) IsRPC(req *Request) bool {
	if req.Pattern != "" {
		return r.routes[req.Pattern].rpc
	}

	return r.routes[routeRequestPattern(req)].rpc || r.routes[req.URL.Path].rpc
}

// IsOperation reports whether req targets a registered operation path.
func (r *RoutePolicy) IsOperation(req *Request) bool {
	if !strings.IsEmpty(req.Pattern) {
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

// IsUnauthenticated reports whether req targets a route that does not require transport token authentication.
func (r *RoutePolicy) IsUnauthenticated(req *Request) bool {
	if !strings.IsEmpty(req.Pattern) {
		return r.routes[req.Pattern].unauthenticated
	}

	if r.routes[routeRequestPattern(req)].unauthenticated {
		return true
	}

	return r.routes[req.URL.Path].unauthenticated
}

// IsRequestStreaming reports whether req targets a route whose request body is streamed incrementally rather than buffered whole.
func (r *RoutePolicy) IsRequestStreaming(req *Request) bool {
	if !strings.IsEmpty(req.Pattern) {
		return r.routes[req.Pattern].requestStreaming
	}

	if r.routes[routeRequestPattern(req)].requestStreaming {
		return true
	}

	return r.routes[req.URL.Path].requestStreaming
}

// IsResponseStreaming reports whether req targets a route whose response body is streamed incrementally rather than buffered whole.
func (r *RoutePolicy) IsResponseStreaming(req *Request) bool {
	if !strings.IsEmpty(req.Pattern) {
		return r.routes[req.Pattern].responseStreaming
	}

	if r.routes[routeRequestPattern(req)].responseStreaming {
		return true
	}

	return r.routes[req.URL.Path].responseStreaming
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

	if options.operation {
		r.routePolicy.operations[routePatternPath(pattern)] = struct{}{}
	}
	if options.rpc || options.unauthenticated || options.requestStreaming || options.responseStreaming {
		r.routePolicy.routes[pattern] = routePolicy{
			rpc:               options.rpc,
			unauthenticated:   options.unauthenticated,
			requestStreaming:  options.requestStreaming,
			responseStreaming: options.responseStreaming,
		}
	}

	r.mux.Handle(pattern, handler)
}

func routePatternPath(pattern string) string {
	return strings.CutAfter(pattern, strings.Space)
}

func routeRequestPattern(req *Request) string {
	return strings.Join(strings.Space, req.Method, req.URL.Path)
}
