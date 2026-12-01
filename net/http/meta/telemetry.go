package meta

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http/internal/meta"
)

// WithRPCMethod attaches a full RPC method such as "/greet.v1.Greeter/SayHello" to the context of
// an outbound HTTP request. Pass the derived context to that request to name it in client logs and spans.
func WithRPCMethod(ctx context.Context, method string) context.Context {
	return meta.WithRPCMethod(ctx, method)
}

// RPCMethod returns the full outbound HTTP RPC method in ctx, or an empty string if unset.
func RPCMethod(ctx context.Context) string {
	return meta.RPCMethod(ctx)
}

// WithURLTemplate attaches a path template such as "/repos/{owner}/{repo}" to the context of one
// outbound HTTP request. Client logs and spans use it for the initial request and discard it on redirects.
// Use a stable template with placeholders for variable segments.
func WithURLTemplate(ctx context.Context, template string) context.Context {
	return meta.WithURLTemplate(ctx, template)
}

// URLTemplate returns the outbound HTTP path template in ctx, or an empty string if unset.
func URLTemplate(ctx context.Context) string {
	return meta.URLTemplate(ctx)
}
