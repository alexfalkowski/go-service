package mvc

import "github.com/alexfalkowski/go-service/v4/transport/auth"

// RouteOption configures MVC route registration.
// The last authentication option wins.
type RouteOption interface {
	apply(opts *routeOptions)
}

type routeOptions struct {
	redirect        *string
	sessionRedirect string
	cacheControl    string
	auth            auth.Policy
}

// StaticOption configures static file response behavior.
// The last authentication option wins.
type StaticOption interface {
	apply(opts *staticOptions)
}

type staticOptions struct {
	routeOptions
}

type routeOptionFunc func(*routeOptions)

func (f routeOptionFunc) apply(o *routeOptions) {
	f(o)
}

type staticOptionFunc func(*staticOptions)

func (f staticOptionFunc) apply(o *staticOptions) {
	f(o)
}

// WithRouteAuth sets the authentication policy for an MVC route.
// Omitting this option leaves the route public.
// See [github.com/alexfalkowski/go-service/v4/net/http.WithRouteAuth] for the supported policies.
// Only the first permission is used. Omit it for [auth.None].
// Without a nonblank permission, the HTTP transport denies access to a protected route.
func WithRouteAuth(kind auth.Kind, permissions ...string) RouteOption {
	policy := auth.NewPolicy(kind, permissions...)
	return routeOptionFunc(func(options *routeOptions) {
		options.auth = policy
	})
}

// WithRouteCacheControl sets the Cache-Control response header before the MVC action runs.
// For a non-empty policy, the HTTP transport enforces no-store until dispatch.
// The action or its failure handler can override it. An empty value restores the route default.
// [Template.CSRFToken] is available only when the response includes no-store.
func WithRouteCacheControl(value string) RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.cacheControl = value
	})
}

// WithRouteRedirect sends a single 303 with an empty body when the action succeeds.
// The controller can return a nil view and model. Failures still use [Action.OnFailure]
// and [Server.Error]. Supply a fixed local path such as /reports at registration.
// An invalid path makes [Server.Route] return false without registering the action.
func WithRouteRedirect(destination string) RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.redirect = &destination
	})
}

// WithSessionRedirect sends unauthenticated [auth.Session] requests to a public GET
// route. Browsers receive a 303 and HTMX requests receive a 204 with HX-Redirect.
// Both responses include Cache-Control: no-store.
// An invalid path, a missing session manager or a missing public GET leaves the response at 401.
// This option does not enable authentication. Use it with [WithRouteAuth].
// See [github.com/alexfalkowski/go-service/v4/net/http.WithRouteSessionRedirect] for destination restrictions.
func WithSessionRedirect(destination string) RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.sessionRedirect = destination
	})
}

// WithStaticAuth sets the authentication policy for each static route.
// Omitting this option leaves the route public.
// See [github.com/alexfalkowski/go-service/v4/net/http.WithRouteAuth] for the supported policies.
// Only the first permission is used. Omit it for [auth.None].
// Without a nonblank permission, the HTTP transport denies access to a protected route.
func WithStaticAuth(kind auth.Kind, permissions ...string) StaticOption {
	policy := auth.NewPolicy(kind, permissions...)
	return staticOptionFunc(func(options *staticOptions) {
		options.auth = policy
	})
}

// WithStaticCacheControl applies the same cache policy as [WithRouteCacheControl]
// to static files, path values and asset bundles. File errors and invalid asset versions use no-store.
func WithStaticCacheControl(value string) StaticOption {
	return staticOptionFunc(func(options *staticOptions) {
		options.cacheControl = value
	})
}

func (s *Server) routeOptions(opts ...RouteOption) *routeOptions {
	if !s.IsDefined() {
		return nil
	}

	options := &routeOptions{}
	for _, opt := range opts {
		opt.apply(options)
	}

	return options
}

func options(opts ...StaticOption) *staticOptions {
	options := &staticOptions{}
	for _, opt := range opts {
		opt.apply(options)
	}

	return options
}
