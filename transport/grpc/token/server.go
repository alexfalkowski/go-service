package token

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v3/net/grpc/method"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/net/header"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/alexfalkowski/go-service/v3/token/access"
	middleware "github.com/grpc-ecosystem/go-grpc-middleware/v2"
)

// NewVerifier returns a [Verifier] backed by token.
//
// A nil token disables verification for methods inheriting the transport default.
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

// VerifierMap associates explicit method token kinds with their configured verifiers.
type VerifierMap map[token.Kind]Verifier

// NewServer constructs gRPC server token interceptors. The default verifier
// handles [token.Inherit]. Explicit kinds require an entry in verifiers.
func NewServer(policy *method.Policy, defaultVerifier Verifier, verifiers VerifierMap, controller access.Controller) *Server {
	return &Server{policy: policy, defaultVerifier: defaultVerifier, verifiers: verifiers, controller: controller}
}

// Server provides gRPC server interceptors for token verification and access control.
type Server struct {
	controller      access.Controller
	defaultVerifier Verifier
	policy          *method.Policy
	verifiers       VerifierMap
}

// UnaryInterceptor verifies the selected bearer and stores its subject in the request context.
// An unavailable explicit verifier or an invalid token returns [codes.Unauthenticated].
func (s *Server) UnaryInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		ctx, err := s.verify(ctx, info.FullMethod)
		if err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// StreamInterceptor verifies the selected bearer once when the stream opens.
// The verified subject is available through the stream context for its lifetime.
func (s *Server) StreamInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx, err := s.verify(stream.Context(), info.FullMethod)
		if err != nil {
			return err
		}

		wrapped := middleware.WrapServerStream(stream)
		wrapped.WrappedContext = ctx
		return handler(srv, wrapped)
	}
}

// UnaryAccessInterceptor checks access after limiting. Explicit token kinds
// require a grant even when no access controller is configured.
func (s *Server) UnaryAccessInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if err := s.checkAccess(ctx, info.FullMethod); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// StreamAccessInterceptor applies the same access rules as [Server.UnaryAccessInterceptor]
// once when the stream opens.
func (s *Server) StreamAccessInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if err := s.checkAccess(stream.Context(), info.FullMethod); err != nil {
			return err
		}
		return handler(srv, stream)
	}
}

func (s *Server) verify(ctx context.Context, fullMethod string) (context.Context, error) {
	kind := s.policy.AuthKind(fullMethod)
	if kind == token.None || (kind == token.Inherit && (s.defaultVerifier == nil || s.policy.IsOperation(fullMethod))) {
		return ctx, nil
	}

	verifier := s.defaultVerifier
	if kind.IsTokenRequired() {
		verifier = s.verifiers[kind]
		if verifier == nil {
			return nil, status.SafeError(codes.Unauthenticated, header.ErrInvalidAuthorization)
		}
	}

	auth := meta.Authorization(ctx).Value()
	sub, err := verifier.Verify(strings.Bytes(auth), fullMethod)
	if err != nil {
		return nil, status.SafeError(codes.Unauthenticated, err)
	}
	return meta.WithAttributes(ctx, meta.WithUserID(meta.Ignored(sub))), nil
}

func (s *Server) checkAccess(ctx context.Context, fullMethod string) error {
	kind := s.policy.AuthKind(fullMethod)
	if kind == token.None || (kind == token.Inherit && (s.controller == nil || s.policy.IsOperation(fullMethod))) {
		return nil
	}
	if s.controller == nil {
		return status.SafeError(codes.PermissionDenied, access.ErrAccessDenied)
	}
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
	return nil
}
