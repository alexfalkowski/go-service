package timeout

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/time"
)

// NewHandler bounds unary requests. Set hasWriteTimeout when write_timeout
// is explicitly configured, including zero, to preserve the server's setting.
func NewHandler(policy *http.RoutePolicy, timeout time.Duration, hasWriteTimeout bool) *Handler {
	return &Handler{routePolicy: policy, timeout: timeout, hasWriteTimeout: hasWriteTimeout}
}

// Handler leaves request and response streaming routes on their own deadlines.
type Handler struct {
	routePolicy     *http.RoutePolicy
	timeout         time.Duration
	hasWriteTimeout bool
}

// ServeHTTP applies the unary timeout to route misses and non-streaming requests.
func (h *Handler) ServeHTTP(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	ctx := req.Context()
	policy := h.routePolicy
	usePolicy := policy != nil && !meta.IsRouteMiss(ctx)
	streaming := usePolicy && (policy.IsRequestStreaming(req) || policy.IsResponseStreaming(req))
	if streaming {
		next(res, req)
		return
	}

	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()

	if !h.hasWriteTimeout {
		deadline, _ := ctx.Deadline()
		_ = http.NewResponseController(res).SetWriteDeadline(deadline.Add(time.DefaultTimeout.Duration()))
	}
	next(res, req.WithContext(ctx))
}
