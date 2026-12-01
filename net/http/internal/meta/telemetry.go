package meta

import "github.com/alexfalkowski/go-service/v3/context"

const (
	rpcMethodKey   = context.Key("http-rpc-method")
	urlTemplateKey = context.Key("http-url-template")
)

// WithRPCMethod attaches the outbound HTTP RPC method to ctx.
func WithRPCMethod(ctx context.Context, method string) context.Context {
	return context.WithValue(ctx, rpcMethodKey, method)
}

// RPCMethod returns the outbound HTTP RPC method in ctx, or an empty string if unset.
func RPCMethod(ctx context.Context) string {
	method, _ := ctx.Value(rpcMethodKey).(string)
	return method
}

// WithURLTemplate attaches the outbound HTTP path template to ctx.
func WithURLTemplate(ctx context.Context, template string) context.Context {
	return context.WithValue(ctx, urlTemplateKey, template)
}

// URLTemplate returns the outbound HTTP path template in ctx, or an empty string if unset.
func URLTemplate(ctx context.Context) string {
	template, _ := ctx.Value(urlTemplateKey).(string)
	return template
}
