package middleware

import (
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/transport/access"
)

// UseRouteHandler skips handler on route misses so the mux can render its own error.
func UseRouteHandler(chain *http.ChainedHandlers, handler http.ChainedHandler) {
	chain.UseFunc(func(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
		if meta.IsRouteMiss(req.Context()) {
			next(res, req)
		} else {
			handler.ServeHTTP(res, req, next)
		}
	})
}

// UseApplicationHandler installs application middleware. When authentication,
// access control or explicit token routes are enabled, it skips route misses
// and rejects changes to the routing inputs before dispatch.
func UseApplicationHandler(chain *http.ChainedHandlers, policy *http.RoutePolicy, auth bool, handler http.ChainedHandler) {
	chain.UseFunc(func(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
		if !auth && !policy.HasTokenRoutes() {
			handler.ServeHTTP(res, req, next)
			return
		}
		if meta.IsRouteMiss(req.Context()) {
			next(res, req)
			return
		}

		// The mux matches again after middleware. Capture routing inputs by value
		// because middleware can mutate the request in place or pass a copy.
		method, host, path := req.Method, req.Host, req.URL.EscapedPath()
		// ServeMux also checks the URL host for CONNECT trailing-slash redirects.
		urlHost := req.URL.Host
		handler.ServeHTTP(res, req, func(res http.ResponseWriter, req *http.Request) {
			if req.Method != method || req.Host != host || req.URL.EscapedPath() != path ||
				(method == http.MethodConnect && req.URL.Host != urlHost) {
				_ = status.WriteError(req.Context(), res, status.SafeError(http.StatusForbidden, access.ErrAccessDenied))
				return
			}
			next(res, req)
		})
	})
}
