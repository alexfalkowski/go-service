package token

import (
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/net/header"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/token"
)

// NewGenerator returns a [Generator] backed by token, or nil if token is nil.
func NewGenerator(token *Token) Generator {
	if token != nil {
		return token
	}
	return nil
}

// Generator is an alias for [token.Generator].
//
// Generators supply Authorization tokens for outbound RPCs, typically scoped to the RPC full method name
// and a caller identity (user id).
type Generator token.Generator

// NewClient constructs gRPC client token interceptors.
func NewClient(id env.UserID, generator Generator) *Client {
	return &Client{id: id, generator: generator}
}

// Client provides gRPC client interceptors that inject Authorization tokens.
type Client struct {
	generator Generator
	id        env.UserID
}

// UnaryInterceptor returns a gRPC unary client interceptor that injects an Authorization token.
//
// For each outbound unary RPC, it passes fullMethod and the user id to the generator.
// Opaque clients reuse a provisioned bearer. The interceptor sets the "authorization" metadata.
//
// The interceptor also stores the Authorization value in the context via [meta.WithAttributes], which can
// be useful for downstream instrumentation. Any existing outgoing "authorization" metadata is replaced so
// stale values do not take precedence over the supplied token.
//
// Failure behavior:
//   - If token generation fails, it returns [codes.Unauthenticated].
//   - If token generation returns an empty token, it returns [codes.Unauthenticated] with
//     [header.ErrInvalidAuthorization].
func (c *Client) UnaryInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, fullMethod string, req, resp any, conn *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		token, err := c.generator.Generate(fullMethod, c.id.String())
		if err != nil {
			return status.SafeError(codes.Unauthenticated, err)
		}

		if len(token) == 0 {
			return status.SafeError(codes.Unauthenticated, header.ErrInvalidAuthorization)
		}

		auth := meta.Ignored(strings.Join(strings.Space, header.BearerAuthorization, bytes.String(token)))

		md := meta.ExtractOutgoing(ctx)
		md.Set("authorization", auth.Value())

		ctx = meta.WithAttributes(ctx, meta.WithAuthorization(auth))
		ctx = meta.NewOutgoingContext(ctx, md)

		return invoker(ctx, fullMethod, req, resp, conn, opts...)
	}
}

// StreamInterceptor returns a gRPC stream client interceptor that injects an Authorization token.
//
// When a stream opens, it passes fullMethod and the user id to the generator.
// Opaque clients reuse a provisioned bearer. The interceptor sets the "authorization" metadata.
//
// The interceptor also stores the Authorization value in the context via [meta.WithAttributes]. Any
// existing outgoing "authorization" metadata is replaced so stale values do not take precedence over the
// supplied token.
//
// Failure behavior:
//   - If token generation fails, it returns [codes.Unauthenticated].
//   - If token generation returns an empty token, it returns [codes.Unauthenticated] with
//     [header.ErrInvalidAuthorization].
func (c *Client) StreamInterceptor() grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, conn *grpc.ClientConn, fullMethod string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		token, err := c.generator.Generate(fullMethod, c.id.String())
		if err != nil {
			return nil, status.SafeError(codes.Unauthenticated, err)
		}

		if len(token) == 0 {
			return nil, status.SafeError(codes.Unauthenticated, header.ErrInvalidAuthorization)
		}

		auth := meta.Ignored(strings.Join(strings.Space, header.BearerAuthorization, bytes.String(token)))

		md := meta.ExtractOutgoing(ctx)
		md.Set("authorization", auth.Value())

		ctx = meta.WithAttributes(ctx, meta.WithAuthorization(auth))
		ctx = meta.NewOutgoingContext(ctx, md)

		return streamer(ctx, desc, conn, fullMethod, opts...)
	}
}
