package token_test

import (
	"context"
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/grpc"
	"github.com/alexfalkowski/go-service/v4/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v4/net/grpc/health"
	"github.com/alexfalkowski/go-service/v4/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v4/net/grpc/method"
	"github.com/alexfalkowski/go-service/v4/net/grpc/status"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	grpctoken "github.com/alexfalkowski/go-service/v4/transport/grpc/token"
	"github.com/stretchr/testify/require"
)

func TestServerMethodAuthentication(t *testing.T) {
	const receive = "/events.v1.EventsService/Receive"
	const subscribe = "/events.v1.EventsService/Subscribe"
	for _, tt := range []struct {
		name       string
		kind       auth.Kind
		permission string
		user       string
		code       codes.Code
	}{
		{"public", auth.None, strings.Empty, strings.Empty, codes.OK},
		{"verified", auth.Opaque, "events:read", test.UserID.String(), codes.OK},
		{"invalid", auth.JWT, "events:read", strings.Empty, codes.Unauthenticated},
		{"unavailable", auth.Paseto, "events:read", strings.Empty, codes.Unauthenticated},
		{"unknown", 255, "events:read", strings.Empty, codes.Unauthenticated},
	} {
		t.Run(tt.name, func(t *testing.T) {
			policy := method.NewPolicy()
			policy.SetAuth(receive, tt.kind, tt.permission)
			policy.SetAuth(subscribe, tt.kind, tt.permission)
			verifiers := grpctoken.VerifierMap{
				auth.Opaque: test.NewVerifier("opaque"),
				auth.JWT:    test.NewVerifier("jwt"),
			}
			server := grpctoken.NewServer(policy, verifiers, nil)
			ctx := meta.WithAttributes(t.Context(), meta.WithAuthorization(meta.Ignored("opaque")))

			unaryCalled := false
			_, err := server.UnaryInterceptor()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: receive}, func(ctx context.Context, _ any) (any, error) {
				unaryCalled = true
				require.Equal(t, tt.user, meta.UserID(ctx).Value())
				return nil, nil
			})
			require.Equal(t, tt.code, status.Code(err), "unary")
			require.Equal(t, tt.code == codes.OK, unaryCalled, "unary handler")

			streamCalled := false
			stream := &test.MetaServerStream{Ctx: ctx}
			err = server.StreamInterceptor()(nil, stream, &grpc.StreamServerInfo{FullMethod: subscribe}, func(_ any, stream grpc.ServerStream) error {
				streamCalled = true
				require.Equal(t, tt.user, meta.UserID(stream.Context()).Value())
				return nil
			})
			require.Equal(t, tt.code, status.Code(err), "stream")
			require.Equal(t, tt.code == codes.OK, streamCalled, "stream handler")
		})
	}
}

func TestServerUnaryAccessInterceptor(t *testing.T) {
	for _, tt := range accessServerTests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if !strings.IsEmpty(tt.user) {
				ctx = meta.WithAttributes(ctx, meta.WithUserID(meta.String(tt.user)))
			}
			policy := method.NewPolicy()
			if tt.operation {
				policy.Operation(tt.method)
			}
			policy.SetAuth(tt.method, tt.kind, tt.permission)
			interceptor := grpctoken.NewServer(policy, nil, tt.controller).UnaryAccessInterceptor()
			called := false

			_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: tt.method}, func(context.Context, any) (any, error) {
				called = true
				return nil, nil
			})

			require.Equal(t, tt.code, status.Code(err))
			require.Equal(t, tt.called, called)
		})
	}
}

func TestServerStreamAccessInterceptor(t *testing.T) {
	for _, tt := range accessServerTests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if !strings.IsEmpty(tt.user) {
				ctx = meta.WithAttributes(ctx, meta.WithUserID(meta.String(tt.user)))
			}
			policy := method.NewPolicy()
			if tt.operation {
				policy.Operation(tt.method)
			}
			policy.SetAuth(tt.method, tt.kind, tt.permission)
			interceptor := grpctoken.NewServer(policy, nil, tt.controller).StreamAccessInterceptor()
			stream := &test.MetaServerStream{Ctx: ctx}
			called := false

			err := interceptor(nil, stream, &grpc.StreamServerInfo{FullMethod: tt.method}, func(any, grpc.ServerStream) error {
				called = true
				return nil
			})

			require.Equal(t, tt.code, status.Code(err))
			require.Equal(t, tt.called, called)
		})
	}
}

type accessServerTest struct {
	permission string
	controller access.Controller
	method     string
	name       string
	user       string
	code       codes.Code
	called     bool
	operation  bool
	kind       auth.Kind
}

var accessServerTests = []accessServerTest{
	{
		name:       "operation method bypasses access",
		method:     health.CheckFullMethodName,
		code:       codes.OK,
		controller: accessControllerFunc(func(context.Context) (bool, error) { return false, test.ErrInvalid }),
		called:     true,
		operation:  true,
	},
	{
		name:       "unauthenticated method bypasses access",
		method:     "/events.v1.EventsService/Receive",
		code:       codes.OK,
		controller: accessControllerFunc(func(context.Context) (bool, error) { return false, test.ErrInvalid }),
		called:     true,
		kind:       auth.None,
	},
	{
		name:       "missing user id is unauthenticated",
		kind:       auth.JWT,
		permission: "greetings:send",
		method:     "/greet.v1.GreeterService/SayHello",
		code:       codes.Unauthenticated,
		controller: accessControllerFunc(func(context.Context) (bool, error) { return true, nil }),
	},
	{
		name:       "explicit token requires policy",
		method:     "/greet.v1.GreeterService/SayHello",
		code:       codes.PermissionDenied,
		user:       "frontend",
		kind:       auth.Opaque,
		permission: "greetings:send",
	},
	{
		name:       "blank permission is denied",
		kind:       auth.JWT,
		permission: " ",
		method:     "/greet.v1.GreeterService/SayHello",
		code:       codes.PermissionDenied,
		user:       "frontend",
		controller: accessControllerFunc(func(context.Context) (bool, error) { return true, nil }),
	},
	{
		name:       "controller error is internal",
		kind:       auth.JWT,
		permission: "greetings:send",
		method:     "/greet.v1.GreeterService/SayHello",
		code:       codes.Internal,
		user:       "frontend",
		controller: accessControllerFunc(func(context.Context) (bool, error) { return false, test.ErrInvalid }),
	},
	{
		name:       "access denial is permission denied",
		kind:       auth.JWT,
		permission: "greetings:send",
		method:     "/greet.v1.GreeterService/SayHello",
		code:       codes.PermissionDenied,
		user:       "frontend",
		controller: accessControllerFunc(func(context.Context) (bool, error) { return false, nil }),
	},
	{
		name:       "access grant calls handler",
		kind:       auth.JWT,
		permission: "greetings:send",
		method:     "/greet.v1.GreeterService/SayHello",
		code:       codes.OK,
		user:       "frontend",
		controller: accessControllerFunc(func(context.Context) (bool, error) { return true, nil }),
		called:     true,
	},
}

type accessControllerFunc func(context.Context) (bool, error)

func (f accessControllerFunc) HasAccess(ctx context.Context, _ string) (bool, error) {
	return f(ctx)
}
