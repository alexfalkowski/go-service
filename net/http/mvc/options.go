package mvc

import "github.com/alexfalkowski/go-service/v3/net/http"

// RouteOption configures MVC route registration.
// The last authentication option wins.
type RouteOption interface {
	apply(opts *routeOptions)
}

type routeOptions struct {
	cacheControl string
	auth         http.AuthKind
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
// See [http.WithRouteAuth] for the supported policies.
func WithRouteAuth(kind http.AuthKind) RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.auth = kind
	})
}

// WithRouteCacheControl sets the Cache-Control response header before the MVC action runs.
// The action or its failure handler can override the value. An empty value leaves the header untouched.
func WithRouteCacheControl(value string) RouteOption {
	return routeOptionFunc(func(options *routeOptions) {
		options.cacheControl = value
	})
}

// WithStaticAuth sets the authentication policy for each static route.
// See [http.WithRouteAuth] for the supported policies.
func WithStaticAuth(kind http.AuthKind) StaticOption {
	return staticOptionFunc(func(options *staticOptions) {
		options.auth = kind
	})
}

// WithStaticCacheControl sets the Cache-Control response header for a static route.
func WithStaticCacheControl(value string) StaticOption {
	return staticOptionFunc(func(options *staticOptions) {
		options.cacheControl = value
	})
}

func options(opts ...StaticOption) *staticOptions {
	options := &staticOptions{}
	for _, opt := range opts {
		opt.apply(options)
	}

	return options
}
