package timeout

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/time"
)

// NewHandler bounds unary requests and leaves the write deadline unchanged when writeGrace is zero.
func NewHandler(policy *http.RoutePolicy, timeout, writeGrace time.Duration) *Handler {
	return &Handler{routePolicy: policy, timeout: timeout, writeGrace: writeGrace}
}

// Handler leaves request and response streaming routes on their own deadlines.
type Handler struct {
	routePolicy *http.RoutePolicy
	timeout     time.Duration
	writeGrace  time.Duration
}

// ServeHTTP applies the unary timeout to route misses and non-streaming requests.
func (h *Handler) ServeHTTP(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	ctx := req.Context()
	policy := h.routePolicy
	if policy != nil && (policy.IsRequestStreaming(req) || policy.IsResponseStreaming(req)) {
		next(res, req)
		return
	}

	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()

	if h.writeGrace > 0 {
		deadline, _ := ctx.Deadline()
		_ = http.NewResponseController(res).SetWriteDeadline(deadline.Add(h.writeGrace.Duration()))
	}
	next(res, req.WithContext(ctx))
}
