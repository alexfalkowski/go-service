package grpc_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/id/uuid"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	v1 "github.com/alexfalkowski/go-service/v3/internal/test/greet/v1"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/health"
	"github.com/alexfalkowski/go-service/v3/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/alexfalkowski/go-service/v3/token/access"
	grpctoken "github.com/alexfalkowski/go-service/v3/transport/grpc/token"
	"github.com/stretchr/testify/require"
)

func TestUnaryHandlerPropagatesTokenError(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(test.NewGenerator("bob", test.ErrGenerate), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(t.Context(), req)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestUnaryHandlerRejectsEmptyAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(test.NewGenerator(strings.Empty, nil), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(t.Context(), req)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestUnaryHandlerRejectsMissingClientAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldToken(nil, test.NewVerifier("test")), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(t.Context(), req)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestRejectsInvalidAuthUnary(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(test.NewGenerator("bob", nil), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)

	ctx := t.Context()
	ctx = meta.AppendToOutgoingContext(ctx, "x-forwarded-for", "127.0.0.1")
	ctx = meta.AppendToOutgoingContext(ctx, "geolocation", "geo:47,11")

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(ctx, req)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestAuthUnaryWithAppend(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldGRPC())

	ctx := t.Context()
	ctx = meta.AppendToOutgoingContext(ctx, grpc.AuthorizationKey, "What Invalid")

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(ctx, req)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestAuthStreamWithAppend(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldGRPC())

	ctx := t.Context()
	ctx = meta.AppendToOutgoingContext(ctx, grpc.AuthorizationKey, "What Invalid")

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	stream, err := client.SayStreamHello(ctx)
	require.NoError(t, err)

	_, err = test.SendStreamHello(t, stream, "test")
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestUnaryHandlerAcceptsLowercaseBearerScheme(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(nil, test.NewVerifier("test")), test.WithWorldGRPC())

	ctx := t.Context()
	ctx = meta.AppendToOutgoingContext(ctx, grpc.AuthorizationKey, "bearer test")

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	resp, err := client.SayHello(ctx, req)
	require.NoError(t, err)
	require.Equal(t, "Hello test", resp.GetMessage())
}

func TestUnaryHandlerAcceptsValidAuthentication(t *testing.T) {
	for _, kind := range []string{"jwt", "paseto"} {
		t.Run(kind, func(t *testing.T) {
			cfg := test.NewToken(kind)
			gen := uuid.NewGenerator()
			tkn := grpctoken.NewToken(grpctoken.TokenParams{Config: cfg, FS: test.FS, ID: gen, Name: test.Name})

			world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(grpctoken.NewGenerator(tkn), tkn), test.WithWorldGRPC())

			conn := test.RequireGRPCConn(t, world)
			t.Cleanup(func() {
				require.NoError(t, conn.Close())
			})

			client := v1.NewGreeterServiceClient(conn)
			req := &v1.SayHelloRequest{Name: "test"}

			resp, err := client.SayHello(t.Context(), req)
			require.NoError(t, err)
			require.Equal(t, "Hello test", resp.GetMessage())
		})
	}
}

func TestOpaqueClientUsesProvisionedBearer(t *testing.T) {
	t.Setenv("STREAM_TOKEN", test.OpaqueToken("stream"))
	cfg := test.NewOpaqueClientToken("env:STREAM_TOKEN")
	tkn := grpctoken.NewToken(grpctoken.TokenParams{Config: cfg, FS: test.FS, Name: "client"})
	world := test.NewStartedWorld(t, test.WithWorldGRPC(), test.WithWorldOpaqueTokens(t, grpctoken.NewGenerator(tkn)))
	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})
	client := v1.NewGreeterServiceClient(conn)

	resp, err := client.SayHello(t.Context(), &v1.SayHelloRequest{Name: "test"})
	require.NoError(t, err)
	require.Equal(t, "Hello test", resp.GetMessage())

	stream, err := client.SayStreamHello(t.Context())
	require.NoError(t, err)
	reply, err := test.SendStreamHello(t, stream, "test")
	require.NoError(t, err)
	require.Equal(t, "Hello test", reply.GetMessage())
}

func TestOpaqueTokenAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldGRPC(), test.WithWorldOpaqueTokens(t, nil))
	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})
	client := v1.NewGreeterServiceClient(conn)

	for _, tt := range []struct {
		name   string
		bearer string
		code   codes.Code
	}{
		{"valid", test.OpaqueToken("stream"), codes.OK},
		{"missing", strings.Empty, codes.Unauthenticated},
		{"invalid", "test_stream_B" + strings.Repeat("A", 42), codes.Unauthenticated},
		{"expired", test.OpaqueToken("expired"), codes.Unauthenticated},
		{"denied", test.OpaqueToken("other"), codes.PermissionDenied},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if !strings.IsEmpty(tt.bearer) {
				ctx = meta.AppendToOutgoingContext(ctx, grpc.AuthorizationKey, "Bearer "+tt.bearer)
			}

			resp, err := client.SayHello(ctx, &v1.SayHelloRequest{Name: "test"})
			require.Equal(t, tt.code, status.Code(err), "unary")
			if err == nil {
				require.Equal(t, "Hello test", resp.GetMessage())
			} else if tt.code == codes.Unauthenticated {
				st, _ := status.FromError(err)
				require.Equal(t, "grpc: unauthenticated", st.Message())
			}

			stream, err := client.SayStreamHello(ctx)
			require.NoError(t, err)
			reply, err := test.SendStreamHello(t, stream, "test")
			require.Equal(t, tt.code, status.Code(err), "stream")
			if err == nil {
				require.Equal(t, "Hello test", reply.GetMessage())
			}
		})
	}
}

func TestOpaqueTokenExemptsPublicAndOperationalMethods(t *testing.T) {
	world := test.NewWorld(t, test.WithWorldGRPCHealth(test.Name.String(), test.StatusURL("200")), test.WithWorldOpaqueTokens(t, nil))
	world.GRPCMethodPolicy.AllowUnauthenticated(v1.GreeterService_SayHello_FullMethodName)
	world.Start()

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	resp, err := v1.NewGreeterServiceClient(conn).SayHello(t.Context(), &v1.SayHelloRequest{Name: "test"})
	require.NoError(t, err)
	require.Equal(t, "Hello test", resp.GetMessage())

	_, err = health.NewClient(conn).List(t.Context(), &health.ListRequest{})
	require.NoError(t, err)
}

func TestUnaryHandlerRejectsDeniedAccess(t *testing.T) {
	controller, err := access.NewController(&access.Config{
		Model:  test.FilePath("configs/rbac.conf"),
		Policy: "p, " + test.UserID.String() + ", grpc:/greet.v1.GreeterService/Other, invoke",
	}, test.FS)
	require.NoError(t, err)

	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(test.NewGenerator("test", nil), test.NewVerifier("test")),
		test.WithWorldAccessController(controller),
		test.WithWorldGRPC(),
	)

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err = client.SayHello(t.Context(), req)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestUnaryHandlerRejectsUnknownTokenKind(t *testing.T) {
	cfg := test.NewToken("none")
	tkn := token.NewToken(cfg, test.FS, nil, test.Name)

	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(test.NewGenerator("test", nil), tkn), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(t.Context(), req)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.Contains(t, err.Error(), grpc.StatusText(codes.Unauthenticated))
}

func TestStreamHandlerAcceptsValidAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(test.NewGenerator("test", nil), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	stream, err := client.SayStreamHello(t.Context())
	require.NoError(t, err)

	resp, err := test.SendStreamHello(t, stream, "test")
	require.NoError(t, err)

	require.Equal(t, "Hello test", resp.GetMessage())
}

func TestRejectsInvalidAuthStream(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(test.NewGenerator("bob", nil), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	stream, err := client.SayStreamHello(t.Context())
	require.NoError(t, err)

	_, err = test.SendStreamHello(t, stream, "test")
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestEmptyAuthStream(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(test.NewGenerator(strings.Empty, nil), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	_, err := client.SayStreamHello(t.Context())
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestStreamHandlerRejectsMissingClientAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(nil, test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	stream, err := client.SayStreamHello(t.Context())
	require.NoError(t, err)

	_, err = test.SendStreamHello(t, stream, "test")
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestTokenErrorAuthStream(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(test.NewGenerator(strings.Empty, test.ErrGenerate), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	_, err := client.SayStreamHello(t.Context())
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}
