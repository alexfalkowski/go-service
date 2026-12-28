package middleware

import (
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/token"
	"github.com/urfave/negroni/v3"
)

// UseAuthHandler verifies browser sessions or bearer tokens according to the matched route.
// Routes can be registered after server construction, so install it even when no
// verifiers are configured. Protected routes reject requests without a verifier.
func UseAuthHandler(chain *http.ChainedHandlers, policy *http.RoutePolicy, verifiers token.VerifierMap, sessions *session.Manager) {
	bearer := token.NewHandler(policy, verifiers)
	UseRouteHandler(chain, negroni.HandlerFunc(func(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
		if policy.AuthKind(req) != auth.Session {
			bearer.ServeHTTP(res, req, next)
			return
		}

		// Cookie authentication alone does not prevent shared caches from reusing a response.
		res.Header().Set(http.CacheControlKey, "no-store")
		ctx := req.Context()
		subject, err := sessions.Verify(req)
		if err != nil {
			_ = status.WriteError(ctx, res, err)
			return
		}

		ctx = meta.WithAttributes(ctx, meta.WithUserID(meta.Ignored(subject)))
		next(res, req.WithContext(ctx))
	}))
}
