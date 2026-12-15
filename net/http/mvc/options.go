package mvc

import "github.com/alexfalkowski/go-service/v3/net/http"

// RouteOption configures MVC route registration.
type RouteOption interface {
	apply(opts *routeOptions)
}

type routeOptions struct {
	cacheControl    string
	unauthenticated bool
}

// StaticOption configures static file response behavior.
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

// WithRouteUnauthenticated marks an MVC route as not requiring transport token authentication.
func WithRouteUnauthenticated() RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.unauthenticated = true
	})
}

// WithRouteCacheControl sets the Cache-Control response header before the MVC action runs.
// The action or its failure handler can override the value. An empty value leaves the header untouched.
func WithRouteCacheControl(value string) RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.cacheControl = value
	})
}

// WithStaticUnauthenticated exempts a static route from transport token authentication and access checks.
func WithStaticUnauthenticated() StaticOption {
	return staticOptionFunc(func(options *staticOptions) {
		options.unauthenticated = true
	})
}

// WithStaticAuthenticated applies the transport's configured token authentication and access policy to a static route.
// It overrides an earlier [WithStaticUnauthenticated] option.
func WithStaticAuthenticated() StaticOption {
	return staticOptionFunc(func(options *staticOptions) {
		options.unauthenticated = false
	})
}

// WithStaticCacheControl sets the Cache-Control response header for a static route.
func WithStaticCacheControl(value string) StaticOption {
	return staticOptionFunc(func(options *staticOptions) {
		options.cacheControl = value
	})
}

func (options *routeOptions) httpOptions() []http.RouteOption {
	if options.unauthenticated {
		return []http.RouteOption{http.WithRouteUnauthenticated()}
	}

	return nil
}

func options(opts ...StaticOption) *staticOptions {
	options := &staticOptions{}
	for _, opt := range opts {
		opt.apply(options)
	}

	return options
}
