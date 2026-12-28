package middleware

import (
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/http"
	httpmeta "github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/http/token"
)

// UseAuthHandler verifies browser sessions or bearer tokens according to the matched route.
// Routes can be registered after server construction, so install it even when no
// verifiers are configured. Protected routes reject requests without a verifier.
func UseAuthHandler(chain *http.ChainedHandlers, params AuthParams) {
	bearer := token.NewHandler(params.RoutePolicy, params.Verifiers)
	chain.UseFunc(func(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
		params.cacheControl(req).Set(res.Header())
		if params.RoutePolicy.AuthKind(req) != auth.Session {
			bearer.ServeHTTP(res, req, next)
			return
		}

		ctx := req.Context()
		subject, proof, err := params.Sessions.Verify(req)
		if err != nil {
			if params.Sessions != nil && status.Code(err) == http.StatusUnauthorized {
				if destination := params.RoutePolicy.SessionRedirect(req, params.Mux); !strings.IsEmpty(destination) {
					redirectSession(res, req, destination)
					return
				}
			}
			_ = status.WriteError(ctx, res, err)
			return
		}

		ctx = meta.WithAttributes(ctx, meta.WithUserID(meta.Ignored(subject)))
		ctx = httpmeta.WithCSRFToken(ctx, proof)
		next(res, req.WithContext(ctx))
	})
}

func redirectSession(res http.ResponseWriter, req *http.Request, destination string) {
	if http.IsHTMX(req) {
		res.Header().Set(http.HXRedirectKey, destination)
		res.WriteHeader(http.StatusNoContent)
		return
	}

	res.Header().Set(http.LocationKey, destination)
	res.WriteHeader(http.StatusSeeOther)
}
