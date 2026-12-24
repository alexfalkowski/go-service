package token

import (
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/net/header"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/alexfalkowski/go-service/v3/token/access"
)

// NewToken constructs a token service or returns nil when authentication is disabled.
func NewToken(cfg *token.Config, fs *os.FS, gen id.Generator, name env.Name) *Token {
	if !cfg.IsEnabled() {
		return nil
	}
	return &Token{Token: token.NewToken(cfg, fs, gen, name)}
}

// Token wraps *[github.com/alexfalkowski/go-service/v3/token.Token] for HTTP transport integration.
//
// It exists so transport-level wiring can keep a distinct type for HTTP token functionality while still
// delegating generation and verification to the underlying token implementation.
type Token struct {
	*token.Token
}

// TokenMap holds one HTTP token service per configured kind.
type TokenMap map[string]*Token

// NewVerifier returns a [Verifier] backed by token.
//
// If token is nil, it returns nil, disabling default verification.
func NewVerifier(token *Token) Verifier {
	if token != nil {
		return token
	}
	return nil
}

// Verifier is the HTTP transport's [token.Verifier].
type Verifier token.Verifier

// VerifierMap associates each route authentication kind with its verifier.
// Use [http.AuthDefault] for the transport default. Configure the map before serving requests.
type VerifierMap map[http.AuthKind]Verifier

// NewHandler selects a verifier by the matched route's authentication kind.
// Routes that inherit the transport policy skip verification when [http.AuthDefault] is absent.
// Routes that require an explicit token kind return 401 when its verifier is absent.
func NewHandler(routePolicy *http.RoutePolicy, verifiers VerifierMap) *Handler {
	return &Handler{routePolicy: routePolicy, verifiers: verifiers}
}

// Handler verifies Authorization headers and injects the verified subject into request metadata.
type Handler struct {
	verifiers   VerifierMap
	routePolicy *http.RoutePolicy
}

// ServeHTTP verifies the request Authorization token and stores the verified subject in the context.
//
// Registered operation paths (health/metrics/etc.) and registered unauthenticated routes bypass verification.
//
// The handler expects an Authorization value to be available in the request context (typically injected by
// [github.com/alexfalkowski/go-service/v3/net/http/meta.Handler]). It passes the request method and path
// to the verifier as the audience. JWT and PASETO verify this audience. Opaque tokens are scoped to
// the service. The standard server checks access for every verified subject.
//
// Behavior:
//   - If verification fails, it returns HTTP 401 with a WWW-Authenticate: Bearer challenge and does not call next.
//   - If verification succeeds, it stores the verified subject as the user id in the request context and calls next.
func (h *Handler) ServeHTTP(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	kind := h.routePolicy.AuthKind(req)
	verifier := h.verifiers[kind]
	if kind == http.AuthNone || (kind == http.AuthDefault && (verifier == nil || h.routePolicy.IsOperation(req))) {
		next(res, req)
		return
	}

	ctx := req.Context()
	sub, err := verify(req, verifier)
	if err != nil {
		res.Header().Set(http.WWWAuthenticateKey, header.BearerAuthorization)
		_ = status.WriteError(req.Context(), res, status.UnauthorizedError(err))
		return
	}

	ctx = meta.WithAttributes(ctx, meta.WithUserID(meta.Ignored(sub)))
	next(res, req.WithContext(ctx))
}

// NewAccessHandler constructs server-side access-control middleware.
//
// A nil controller denies all verified requests except registered exemptions.
func NewAccessHandler(routePolicy *http.RoutePolicy, controller access.Controller) *AccessHandler {
	return &AccessHandler{routePolicy: routePolicy, controller: controller}
}

// AccessHandler enforces access policy for token-authenticated requests.
type AccessHandler struct {
	controller  access.Controller
	routePolicy *http.RoutePolicy
}

// ServeHTTP checks the verified user id against the configured access policy.
//
// Registered operation paths (health/metrics/etc.) and registered unauthenticated routes bypass access
// control. On protected routes, a missing verified user id returns HTTP 401 with a WWW-Authenticate: Bearer
// challenge. Policy denials return HTTP 403 and policy evaluation errors return HTTP 500.
func (h *AccessHandler) ServeHTTP(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	if h.routePolicy.IsOperation(req) || h.routePolicy.IsUnauthenticated(req) {
		next(res, req)
		return
	}

	ctx := req.Context()
	if meta.UserID(ctx).IsEmpty() {
		res.Header().Set(http.WWWAuthenticateKey, header.BearerAuthorization)
		_ = status.WriteError(req.Context(), res, status.UnauthorizedError(header.ErrInvalidAuthorization))
		return
	}

	var ok bool
	if h.controller != nil {
		var err error
		ok, err = h.controller.HasAccess(ctx)
		if err != nil {
			_ = status.WriteError(req.Context(), res, status.InternalServerError(err))
			return
		}
	}
	if !ok {
		_ = status.WriteError(req.Context(), res, status.SafeError(http.StatusForbidden, access.ErrAccessDenied))
		return
	}

	next(res, req)
}

// NewGenerator returns a [Generator] backed by token, or nil if token is nil.
func NewGenerator(token *Token) Generator {
	if token != nil {
		return token
	}
	return nil
}

// Generator is an alias for [token.Generator].
//
// Generators supply Authorization tokens for outbound HTTP requests, typically scoped to the request method
// and path plus a caller identity (user id).
type Generator token.Generator

// NewRoundTripper constructs client-side token injection middleware for HTTP requests.
//
// For each outbound request, the RoundTripper obtains a token and sets the request's Authorization
// header to a single `Bearer` value.
//
// Callers should only install this RoundTripper when generator is non-nil.
func NewRoundTripper(id env.UserID, generator Generator, hrt http.RoundTripper) *RoundTripper {
	return &RoundTripper{RoundTripper: hrt, id: id, generator: generator}
}

// RoundTripper wraps an underlying [http.RoundTripper] and adds Authorization headers.
type RoundTripper struct {
	http.RoundTripper
	generator Generator
	id        env.UserID
}

// RoundTrip sets the Authorization header using the supplied token.
//
// For each request, it passes the method, path, and configured user id to the generator.
// Opaque clients reuse a provisioned credential. The result replaces the Authorization header.
//
// Failure behavior:
//   - If token generation fails, it returns an unauthorized status error.
//   - If token generation returns an empty token, it returns an unauthorized status error with [header.ErrInvalidAuthorization].
//   - If the request is a cross-origin redirect, it returns [http.ErrUseLastResponse] without forwarding
//     credentials to the redirected origin.
func (r *RoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return http.ClosingRoundTripper(r.roundTrip).RoundTrip(req)
}

func (r *RoundTripper) roundTrip(req *http.Request) (*http.Response, error, bool) {
	if http.IsCrossOriginRedirect(req) {
		return nil, http.ErrUseLastResponse, true
	}

	token, err := r.generator.Generate(audience(req), r.id.String())
	if err != nil {
		return nil, status.UnauthorizedError(err), true
	}
	if len(token) == 0 {
		return nil, status.UnauthorizedError(header.ErrInvalidAuthorization), true
	}

	auth := meta.Ignored(strings.Join(strings.Space, header.BearerAuthorization, bytes.String(token)))
	ctx := meta.WithAttributes(req.Context(), meta.WithAuthorization(auth))

	clonedReq := req.Clone(ctx)
	if clonedReq.Header == nil {
		clonedReq.Header = http.Header{}
	}
	clonedReq.Header.Set("Authorization", auth.Value())

	res, err := r.RoundTripper.RoundTrip(clonedReq)
	return res, err, false
}

func verify(req *http.Request, verifier Verifier) (string, error) {
	if verifier == nil || len(req.Header.Values(http.AuthorizationKey)) > 1 {
		return strings.Empty, header.ErrInvalidAuthorization
	}

	auth := strings.Bytes(meta.Authorization(req.Context()).Value())
	return verifier.Verify(auth, audience(req))
}

func audience(req *http.Request) string {
	return strings.Join(strings.Space, req.Method, req.URL.Path)
}
