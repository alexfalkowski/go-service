package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	grpctelemetry "github.com/alexfalkowski/go-service/v3/net/grpc/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc/stats"
)

// NewHandler returns a gRPC server stats handler that skips spans and metrics for
// operation methods and RPCs matched by filter while preserving incoming trace context.
// It returns nil when instrumentation is disabled and both policy and filter are nil.
func NewHandler(policy *grpc.MethodPolicy, filter *telemetry.RequestFilter) stats.Handler {
	instrument := metrics.IsEnabled() || tracer.IsEnabled()
	if policy == nil && filter == nil {
		if !instrument {
			return nil
		}
		return grpctelemetry.NewServerHandler()
	}

	handler := &requestStats{policy: policy, filter: filter}
	if instrument {
		handler.included = grpctelemetry.NewServerHandler()
		handler.excluded = grpctelemetry.NewServerHandler(otelgrpc.WithFilter(func(*stats.RPCTagInfo) bool {
			return false
		}))
	}
	return handler
}

type requestStats struct {
	included stats.Handler
	excluded stats.Handler
	policy   *grpc.MethodPolicy
	filter   *telemetry.RequestFilter
}

func (h *requestStats) TagRPC(ctx context.Context, info *stats.RPCTagInfo) context.Context {
	handler := h.handler(ctx)
	if (h.policy != nil && h.policy.IsOperation(info.FullMethodName)) || h.filter.Excludes(telemetry.Request{FullMethod: info.FullMethodName}) {
		ctx = telemetry.WithRequestExcluded(ctx)
		handler = h.excluded
	}
	if handler != nil {
		return handler.TagRPC(ctx, info)
	}
	return ctx
}

func (h *requestStats) HandleRPC(ctx context.Context, event stats.RPCStats) {
	// A later stats handler can replace otelgrpc's recording flag in ctx.
	if h.included != nil && !telemetry.IsRequestExcluded(ctx) {
		h.included.HandleRPC(ctx, event)
	}
}

func (h *requestStats) TagConn(ctx context.Context, info *stats.ConnTagInfo) context.Context {
	if h.included != nil {
		return h.included.TagConn(ctx, info)
	}
	return ctx
}

func (h *requestStats) HandleConn(ctx context.Context, event stats.ConnStats) {
	if h.included != nil {
		h.included.HandleConn(ctx, event)
	}
}

func (h *requestStats) handler(ctx context.Context) stats.Handler {
	if telemetry.IsRequestExcluded(ctx) {
		return h.excluded
	}
	return h.included
}
