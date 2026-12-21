package limiter

import (
	"strconv"

	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/net/http"
	httpmeta "github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/transport/limiter"
	"github.com/alexfalkowski/go-signal/v2"
)

// KeyMap is an alias for [limiter.KeyMap].
//
// It maps limiter key kinds (for example, "user-agent" or "ip") to functions that derive a rate-limit key
// from the request context.
type KeyMap = limiter.KeyMap

// NewServerLimiter constructs an HTTP server-side rate limiter.
//
// If cfg is disabled, it returns (nil, nil) so callers can treat the limiter as not configured.
//
// The returned limiter is backed by [limiter.NewLimiter] and is registered with the provided lifecycle.
// The `keys` map controls how request contexts are turned into limiter keys (for example, per user-agent).
func NewServerLimiter(lc signal.Lifecycle, keys KeyMap, cfg *limiter.Config) (*Server, error) {
	if !cfg.IsEnabled() {
		return nil, nil
	}

	rateLimiter, err := limiter.NewLimiter(lc, keys, cfg)
	if err != nil {
		return nil, err
	}

	return &Server{rateLimiter}, nil
}

// Server wraps *[limiter.Limiter] for HTTP server integration.
type Server struct {
	*limiter.Limiter
}

// NewHandler constructs a server-side rate limiting Negroni handler.
//
// Callers should only install this handler when limiter is non-nil.
func NewHandler(routePolicy *http.RoutePolicy, limiter *Server) *Handler {
	return &Handler{routePolicy: routePolicy, limiter: limiter}
}

// Handler applies server-side rate limiting.
type Handler struct {
	limiter     *Server
	routePolicy *http.RoutePolicy
}

// ServeHTTP enforces the configured limiter.
//
// Registered operation paths (health/metrics/etc.) bypass limiting.
//
// Behavior:
//   - If the limiter returns an error, it writes an internal server error response.
//   - It writes RateLimit and RateLimit-Policy headers describing the current decision.
//   - If the request is not allowed, it writes an HTTP 429 response with Retry-After when reset timing is available.
//   - Otherwise it stores the underlying limiter on the request context (see [httpmeta.WithLimiter]) and calls next.
//
// Context population:
//
// The stream-open decision above charges one token per request, matching every other route. Streaming
// routes charge additional tokens per message by retrieving the same limiter from the context via
// [httpmeta.Limiter] and calling Take again from [net/http/content/stream.Stream.Send] and
// [net/http/content/stream.RequestStream.Recv]; the RateLimit/RateLimit-Policy headers above still describe only
// this stream-open decision, since HTTP headers cannot be re-sent once a streaming response is committed.
func (h *Handler) ServeHTTP(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	if h.routePolicy.IsOperation(req) {
		next(res, req)
		return
	}

	ctx := req.Context()
	if httpmeta.IsRouteMiss(ctx) {
		// A decoded path can equal a registered pattern. The colon makes this
		// prefix invalid as an HTTP method, keeping miss keys separate.
		ctx = meta.WithAttributes(ctx, meta.WithServiceMethod(meta.Ignored("miss: "+req.URL.Path)))
	}

	decision, err := h.limiter.TakeDecision(ctx)
	if err != nil {
		_ = status.WriteError(req.Context(), res, status.InternalServerError(err))
		return
	}

	res.Header().Set("Ratelimit", decision.Header())
	res.Header().Set("Ratelimit-Policy", decision.PolicyHeader())

	if !decision.Allowed() {
		if resetAfter := decision.ResetAfterSeconds(); resetAfter > 0 {
			res.Header().Set("Retry-After", strconv.FormatUint(resetAfter, 10))
		}

		_ = status.WriteError(req.Context(), res, status.Error(http.StatusTooManyRequests, http.StatusText(http.StatusTooManyRequests)))
		return
	}

	ctx = httpmeta.WithLimiter(req.Context(), h.limiter.Limiter)
	next(res, req.WithContext(ctx))
}

// NewClientLimiter constructs an HTTP client-side rate limiter.
//
// If cfg is disabled, it returns (nil, nil) so callers can treat the limiter as not configured.
//
// The returned limiter is backed by [limiter.NewLimiter] and is registered with the provided lifecycle.
// The `keys` map controls how request contexts are turned into limiter keys.
func NewClientLimiter(lc signal.Lifecycle, keys KeyMap, cfg *limiter.Config) (*Client, error) {
	if !cfg.IsEnabled() {
		return nil, nil
	}

	rateLimiter, err := limiter.NewLimiter(lc, keys, cfg)
	if err != nil {
		return nil, err
	}

	return &Client{rateLimiter}, nil
}

// Client wraps *[limiter.Limiter] for HTTP client integration.
type Client struct {
	*limiter.Limiter
}

// NewRoundTripper constructs an HTTP RoundTripper that enforces rate limiting on outbound requests.
//
// The returned RoundTripper calls [limiter.Take] before delegating to the underlying transport.
// A quota configured for "/" also applies to URLs with an empty path.
// Callers should only install this RoundTripper when limiter is non-nil.
func NewRoundTripper(limiter *Client, rt http.RoundTripper) *RoundTripper {
	return &RoundTripper{limiter: limiter, RoundTripper: rt}
}

// RoundTripper wraps an underlying [http.RoundTripper] and applies client-side rate limiting.
type RoundTripper struct {
	limiter *Client
	http.RoundTripper
}

// RoundTrip enforces the configured limiter.
//
// Behavior:
//   - If `Take` returns an error, RoundTrip returns that error.
//   - If the request is not allowed, it returns an HTTP 429 status error.
//   - Otherwise, it delegates to the underlying RoundTripper.
func (r *RoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return http.ClosingRoundTripper(r.roundTrip).RoundTrip(req)
}

func (r *RoundTripper) roundTrip(req *http.Request) (*http.Response, error, bool) {
	ctx := req.Context()
	// HTTP sends "/" for an empty path. Keep the original metadata for default quotas.
	if strings.IsEmpty(req.URL.Path) && r.limiter.HasPath("/") {
		ctx = meta.WithAttributes(ctx, meta.WithServiceMethod(meta.Ignored("/")))
	}

	ok, _, err := r.limiter.Take(ctx)
	if err != nil {
		return nil, err, true
	}

	if !ok {
		return nil, status.LocalError(status.Error(http.StatusTooManyRequests, http.StatusText(http.StatusTooManyRequests))), true
	}

	res, err := r.RoundTripper.RoundTrip(req)
	return res, err, false
}
