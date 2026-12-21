package token

import (
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/id"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v3/net/grpc/method"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/net/header"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/alexfalkowski/go-service/v3/token/access"
	middleware "github.com/grpc-ecosystem/go-grpc-middleware/v2"
)

// TokenParams defines the dependencies for [NewToken].
type TokenParams struct {
	// ID generates identifiers for signed tokens.
	ID id.Generator

	// Config selects the token kind and its settings.
	Config *token.Config

	// FS resolves signing keys, verification keys, and opaque bearer sources.
	FS *os.FS

	// Name scopes opaque tokens to the service.
	Name env.Name
}

// NewToken constructs a token service or returns nil when authentication is disabled.
func NewToken(params TokenParams) *Token {
	if !params.Config.IsEnabled() {
		return nil
	}
	return &Token{Token: token.NewToken(params.Config, params.FS, params.ID, params.Name)}
}

// Token wraps *[github.com/alexfalkowski/go-service/v3/token.Token] for gRPC transport integration.
//
// It exists so transport-level wiring can keep a distinct type for gRPC token functionality while still
// delegating generation and verification to the underlying token implementation.
type Token struct {
	*token.Token
}

// NewVerifier returns a [Verifier] backed by token.
//
// If token is nil, it returns nil. This pattern allows DI graphs to inject a verifier only when token auth
// is enabled/configured, and to leave verification interceptors disabled otherwise.
func NewVerifier(token *Token) Verifier {
	if token != nil {
		return token
	}
	return nil
}

// Verifier is an alias for [token.Verifier].
//
// Verifiers validate Authorization tokens and typically return a "subject" string (the authenticated
// principal) on success.
type Verifier token.Verifier

// NewServer constructs gRPC server token interceptors.
func NewServer(policy *method.Policy, verifier Verifier, controller access.Controller) *Server {
	return &Server{policy: policy, verifier: verifier, controller: controller}
}

// Server provides gRPC server interceptors for token verification and access control.
type Server struct {
	controller access.Controller
	policy     *method.Policy
	verifier   Verifier
}

// UnaryInterceptor returns a gRPC unary server interceptor that verifies Authorization tokens.
//
// Operation and unauthenticated methods bypass verification.
//
// The interceptor expects an Authorization value to have been extracted into the context by the metadata
// interceptor ([github.com/alexfalkowski/go-service/v3/net/grpc/meta.NewServer]). It passes the RPC's
// FullMethod to the verifier as the audience. JWT and PASETO verify this audience. Opaque tokens are
// scoped to the service. Use access control to restrict which methods an opaque token's subject may invoke.
//
// Behavior:
//   - If verification fails, it returns [codes.Unauthenticated].
//   - If verification succeeds, it stores the verified subject as the user id in the context and invokes
//     the handler.
//
// Callers should only install this interceptor when the server has a non-nil verifier.
func (s *Server) UnaryInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if bypassAuth(s.policy, info.FullMethod) {
			return handler(ctx, req)
		}

		auth := meta.Authorization(ctx).Value()

		sub, err := s.verifier.Verify(strings.Bytes(auth), info.FullMethod)
		if err != nil {
			return nil, status.SafeError(codes.Unauthenticated, err)
		}

		ctx = meta.WithAttributes(ctx, meta.WithUserID(meta.Ignored(sub)))
		return handler(ctx, req)
	}
}

// StreamInterceptor returns a gRPC stream server interceptor that verifies Authorization tokens.
//
// Operation and unauthenticated methods bypass verification.
//
// The interceptor expects an Authorization value to have been extracted into the stream context by the
// metadata interceptor ([github.com/alexfalkowski/go-service/v3/net/grpc/meta.NewServer]). It passes the RPC's
// FullMethod to the verifier as the audience. JWT and PASETO verify this audience. Opaque tokens are
// scoped to the service. Use access control to restrict which methods an opaque token's subject may invoke.
//
// Behavior:
//   - If verification fails, it returns [codes.Unauthenticated].
//   - If verification succeeds, it injects the verified subject as the user id into the stream context and
//     invokes the handler using a wrapped stream (`go-grpc-middleware` wrapper) that carries the new context.
//
// Callers should only install this interceptor when the server has a non-nil verifier.
func (s *Server) StreamInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if bypassAuth(s.policy, info.FullMethod) {
			return handler(srv, stream)
		}

		ctx := stream.Context()
		auth := meta.Authorization(ctx).Value()

		sub, err := s.verifier.Verify(strings.Bytes(auth), info.FullMethod)
		if err != nil {
			return status.SafeError(codes.Unauthenticated, err)
		}

		ctx = meta.WithAttributes(ctx, meta.WithUserID(meta.Ignored(sub)))
		wrapped := middleware.WrapServerStream(stream)
		wrapped.WrappedContext = ctx

		return handler(srv, wrapped)
	}
}

// UnaryAccessInterceptor returns a gRPC unary server interceptor that enforces access policy.
//
// Operation and unauthenticated methods bypass access control. For application RPCs, a missing verified user id is treated
// as unauthenticated, a policy denial returns [codes.PermissionDenied], and policy evaluation errors return
// [codes.Internal].
func (s *Server) UnaryAccessInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if bypassAuth(s.policy, info.FullMethod) {
			return handler(ctx, req)
		}

		if meta.UserID(ctx).IsEmpty() {
			return nil, status.SafeError(codes.Unauthenticated, header.ErrInvalidAuthorization)
		}

		ok, err := s.controller.HasAccess(ctx)
		if err != nil {
			return nil, status.SafeError(codes.Internal, err)
		}
		if !ok {
			return nil, status.SafeError(codes.PermissionDenied, access.ErrAccessDenied)
		}

		return handler(ctx, req)
	}
}

// StreamAccessInterceptor returns a gRPC stream server interceptor that enforces access policy.
//
// Operation and unauthenticated methods bypass access control. For application RPCs, a missing verified user id is treated
// as unauthenticated, a policy denial returns [codes.PermissionDenied], and policy evaluation errors return
// [codes.Internal].
func (s *Server) StreamAccessInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if bypassAuth(s.policy, info.FullMethod) {
			return handler(srv, stream)
		}

		ctx := stream.Context()
		if meta.UserID(ctx).IsEmpty() {
			return status.SafeError(codes.Unauthenticated, header.ErrInvalidAuthorization)
		}

		ok, err := s.controller.HasAccess(ctx)
		if err != nil {
			return status.SafeError(codes.Internal, err)
		}
		if !ok {
			return status.SafeError(codes.PermissionDenied, access.ErrAccessDenied)
		}

		return handler(srv, stream)
	}
}

func bypassAuth(policy *method.Policy, fullMethod string) bool {
	return policy.IsOperation(fullMethod) || policy.IsUnauthenticated(fullMethod)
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
//
// Callers should only install this interceptor when the client has a non-nil generator.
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
//
// Callers should only install this interceptor when the client has a non-nil generator.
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
