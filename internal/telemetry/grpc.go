package telemetry

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-sync"
	"google.golang.org/grpc/stats"
)

type clientSpanKey struct{}

// WithGRPCClientSpan lets a standalone RPC without a parent trace use its first attempt's span.
func WithGRPCClientSpan(ctx context.Context) context.Context {
	if tracer.SpanContextFromContext(ctx).IsValid() {
		return ctx
	}
	return context.WithValue(ctx, clientSpanKey{}, new(sync.Pointer[tracer.SpanContext]))
}

// GRPCClientHandler captures the span started by the embedded stats handler.
type GRPCClientHandler struct{ stats.Handler }

// TagRPC runs on a derived attempt context which the logging interceptor never receives.
func (h GRPCClientHandler) TagRPC(ctx context.Context, info *stats.RPCTagInfo) context.Context {
	ctx = h.Handler.TagRPC(ctx, info)
	if first, ok := ctx.Value(clientSpanKey{}).(*sync.Pointer[tracer.SpanContext]); ok {
		span := tracer.SpanContextFromContext(ctx)
		if span.IsValid() {
			first.CompareAndSwap(nil, &span)
		}
	}
	return ctx
}

// GRPCClientContext restores the RPC span for logging, leaving local rejections untraced.
func GRPCClientContext(ctx context.Context) context.Context {
	if first, ok := ctx.Value(clientSpanKey{}).(*sync.Pointer[tracer.SpanContext]); ok {
		if span := first.Load(); span != nil {
			return tracer.ContextWithSpanContext(ctx, *span)
		}
	}
	return ctx
}
