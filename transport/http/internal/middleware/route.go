package middleware

import (
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/transport/access"
)

// UseApplicationHandler installs application middleware. When authentication,
// access control or explicit token routes are enabled, it skips route misses
// and rejects changes to the routing inputs before dispatch. Permitted rewrites
// use the destination route's cache policy.
func UseApplicationHandler(chain *http.ChainedHandlers, params AppParams, handler http.ChainedHandler) {
	chain.UseFunc(func(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
		guard := params.guardRoutes()
		if guard && params.RoutePolicy.IsRouteMiss(req) {
			next(res, req)
			return
		}

		// The mux matches again after middleware. Capture routing inputs by value
		// because middleware can mutate the request in place or pass a copy.
		method, host, path := req.Method, req.Host, req.URL.EscapedPath()
		// ServeMux also checks the URL host for CONNECT trailing-slash redirects.
		urlHost := req.URL.Host
		pattern := req.Pattern
		cache := params.cacheControl(req)
		handler.ServeHTTP(res, req, func(res http.ResponseWriter, req *http.Request) {
			if req.Method != method || req.Host != host || req.URL.EscapedPath() != path ||
				(method == http.MethodConnect && req.URL.Host != urlHost) {
				if guard {
					_ = status.WriteError(req.Context(), res, status.SafeError(http.StatusForbidden, access.ErrAccessDenied))
					return
				}

				_, req.Pattern = params.Mux.Handler(req)
				updateCacheControl(res.Header(), cache, params.cacheControl(req))
			} else {
				// Clearing Pattern alone must not turn a match into a miss for later middleware.
				req.Pattern = pattern
			}
			next(res, req)
		})
	})
}

// Preserve an explicit header override by application middleware.
func updateCacheControl(header http.Header, previous, current http.CacheControl) {
	if http.GetCacheControl(header) == previous {
		header.Del(http.CacheControlKey)
		current.Set(header)
	}
}
