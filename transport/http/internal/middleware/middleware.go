package middleware

import (
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/token"
)

// RouteParams supplies routing and token dependencies shared by both handlers.
type RouteParams struct {
	// Mux resolves session redirects and rewritten requests.
	Mux *http.ServeMux

	// RoutePolicy selects authentication and cache behavior for the matched route.
	RoutePolicy *http.RoutePolicy

	// Verifiers maps bearer token kinds to their verifiers.
	Verifiers token.VerifierMap
}

// The router applies the full policy at dispatch. Until then a redirect or
// rejection must not inherit the successful response's cache lifetime.
func (p RouteParams) cacheControl(req *http.Request) http.CacheControl {
	cache := p.RoutePolicy.CacheControl(req)
	if cache.IsEmpty() || cache.IsNoStore() {
		return cache
	}

	return http.CacheControlNoStore
}

// AuthParams supplies dependencies for [UseAuthHandler].
type AuthParams struct {
	RouteParams

	// Sessions verifies browser sessions when a session store is enabled.
	Sessions *session.Manager
}

// AppParams supplies dependencies for [UseApplicationHandler].
type AppParams struct {
	RouteParams

	// Access authorizes verified identities.
	Access access.Controller
}

// Check on each request because routes can be registered after server construction.
func (p AppParams) guardRoutes() bool {
	return p.Access != nil || p.Verifiers != nil || p.RoutePolicy.HasTokenRoutes()
}
