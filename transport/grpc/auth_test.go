package grpc_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	v1 "github.com/alexfalkowski/go-service/v4/internal/test/greet/v1"
	"github.com/alexfalkowski/go-service/v4/net/grpc"
	"github.com/alexfalkowski/go-service/v4/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v4/net/grpc/health"
	"github.com/alexfalkowski/go-service/v4/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v4/net/grpc/status"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	grpctoken "github.com/alexfalkowski/go-service/v4/transport/grpc/token"
	"github.com/stretchr/testify/require"
)

func TestUnaryHandlerPropagatesTokenError(t *testing.T) {
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator("bob", test.ErrGenerate), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:send")
	world.Start()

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
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator(strings.Empty, nil), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:send")
	world.Start()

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
	world := test.NewWorld(t, test.WithWorldToken(auth.JWT, nil, test.NewVerifier("test")), test.WithWorldGRPC())
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:send")
	world.Start()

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
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator("bob", nil), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:send")
	world.Start()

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
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, nil, test.NewVerifier("test")),
		test.WithWorldAccessPolicy(t, "grpc-unary.csv"),
		test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:send")
	world.Start()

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
	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			cfg := test.NewToken()
			tkn := grpctoken.NewToken(cfg, kind, test.FS, uuid.NewGenerator(), test.Name)

			world := test.NewWorld(t,
				test.WithWorldTelemetry("otlp"),
				test.WithWorldToken(kind, tkn, tkn),
				test.WithWorldAccessPolicy(t, "grpc-unary.csv"),
				test.WithWorldGRPC(),
			)
			world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, kind, "greetings:send")
			world.Start()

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
	tkn := grpctoken.NewToken(cfg, auth.Opaque, test.FS, nil, "client")
	world := test.NewWorld(t, test.WithWorldGRPC(), test.WithWorldOpaqueTokens(t, tkn))
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.Opaque, "greetings:send")
	world.Start()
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
	t.Run("explicit service policy", func(t *testing.T) {
		world := test.NewWorld(t, test.WithWorldGRPC(), test.WithWorldOpaqueTokens(t, nil))
		world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.Opaque, "greetings:send")
		world.Start()
		checkOpaqueAuthentication(t, world)
	})

	t.Run("explicit requirement overrides operation", func(t *testing.T) {
		cfg := test.NewInsecureTransportConfig()
		cfg.GRPC.Token = test.NewToken()
		cfg.GRPC.Token.Opaque = test.NewOpaqueConfig(t).Transport.GRPC.Token.Opaque
		world := test.NewWorld(t, test.WithWorldGRPC(), test.WithWorldTransportConfig(cfg),
			test.WithWorldAccessPolicy(t, "grpc-reporting.csv"))

		policy := world.GRPCMethodPolicy
		policy.Operation(v1.GreeterService_SayHello_FullMethodName)
		policy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.Opaque, "greetings:send")
		policy.Operation(v1.GreeterService_SayStreamHello_FullMethodName)
		checkOpaqueAuthentication(t, world.Start())
	})
}

func TestMethodTokenKinds(t *testing.T) {
	const grants = "grpc-greeter.csv"
	const httpOnly = "http-reports.csv"

	for _, tt := range []struct {
		name       string
		bearer     auth.Kind
		service    auth.Kind
		stream     auth.Kind
		policy     string
		unaryCode  codes.Code
		streamCode codes.Code
	}{
		{"no authentication policy", auth.JWT, auth.None, auth.None, httpOnly, codes.OK, codes.OK},
		{"unary grant only", auth.JWT, auth.JWT, auth.JWT, "grpc-unary.csv", codes.OK, codes.PermissionDenied},
		{"stream grant only", auth.JWT, auth.JWT, auth.JWT, "grpc-stream.csv", codes.PermissionDenied, codes.OK},
		{"JWT", auth.JWT, auth.JWT, auth.Paseto, grants, codes.OK, codes.Unauthenticated},
		{"PASETO", auth.Paseto, auth.JWT, auth.Paseto, grants, codes.Unauthenticated, codes.OK},
		{"no policy", auth.JWT, auth.JWT, auth.JWT, strings.Empty, codes.PermissionDenied, codes.PermissionDenied},
		{"HTTP grant only", auth.Paseto, auth.Paseto, auth.Paseto, httpOnly, codes.PermissionDenied, codes.PermissionDenied},
		{"missing verifier", auth.JWT, auth.Opaque, auth.Opaque, grants, codes.Unauthenticated, codes.Unauthenticated},
		{"public method overrides service", auth.Paseto, auth.JWT, auth.None, strings.Empty, codes.Unauthenticated, codes.OK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := test.NewInsecureTransportConfig()
			cfg.GRPC.Token = test.NewToken()
			generator := grpctoken.NewToken(cfg.GRPC.Token, tt.bearer, test.FS, uuid.NewGenerator(), test.Name)
			opts := []test.WorldOption{
				test.WithWorldGRPC(),
				test.WithWorldTransportConfig(cfg),
				test.WithWorldToken(tt.bearer, generator, nil),
			}
			if !strings.IsEmpty(tt.policy) {
				opts = append(opts, test.WithWorldAccessPolicy(t, tt.policy))
			}
			world := test.NewWorld(t, opts...)
			if tt.service != auth.None {
				world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, tt.service, "greetings:send")
				if tt.stream == auth.None {
					world.GRPCMethodPolicy.SetAuth(v1.GreeterService_SayStreamHello_FullMethodName, auth.None)
				} else {
					world.GRPCMethodPolicy.SetAuth(v1.GreeterService_SayStreamHello_FullMethodName, tt.stream, "greetings:stream")
				}
			}
			conn := test.RequireGRPCConn(t, world.Start())
			t.Cleanup(func() {
				require.NoError(t, conn.Close())
			})

			client := v1.NewGreeterServiceClient(conn)
			_, err := client.SayHello(t.Context(), &v1.SayHelloRequest{Name: "test"})
			require.Equal(t, tt.unaryCode, status.Code(err), "unary")

			stream, err := client.SayStreamHello(t.Context())
			require.NoError(t, err)
			_, err = test.SendStreamHello(t, stream, "test")
			require.Equal(t, tt.streamCode, status.Code(err), "stream")
		})
	}
}

func TestMethodTokenRequiresConfiguration(t *testing.T) {
	world := test.NewWorld(t, test.WithWorldGRPC())
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.Opaque, "greetings:send")
	conn := test.RequireGRPCConn(t, world.Start())
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})
	client := v1.NewGreeterServiceClient(conn)

	ctx := meta.AppendToOutgoingContext(t.Context(), grpc.AuthorizationKey, "Bearer "+test.OpaqueToken("stream"))
	_, err := client.SayHello(ctx, &v1.SayHelloRequest{Name: "test"})
	require.Equal(t, codes.Unauthenticated, status.Code(err), "unary")

	stream, err := client.SayStreamHello(ctx)
	require.NoError(t, err)
	_, err = test.SendStreamHello(t, stream, "test")
	require.Equal(t, codes.Unauthenticated, status.Code(err), "stream")
}

func TestMethodOverridesPublicService(t *testing.T) {
	for _, tt := range []struct {
		name  string
		first bool
	}{
		{"method first", true},
		{"service first", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			world := test.NewWorld(t, test.WithWorldGRPC(), test.WithWorldTransportConfig(test.NewOpaqueConfig(t).Transport),
				test.WithWorldAccessPolicy(t, "grpc-reporting-unary.csv"))
			policy := world.GRPCMethodPolicy
			if tt.first {
				policy.SetAuth(v1.GreeterService_SayHello_FullMethodName, auth.Opaque, "greetings:send")
				policy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.None)
			} else {
				policy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.None)
				policy.SetAuth(v1.GreeterService_SayHello_FullMethodName, auth.Opaque, "greetings:send")
			}
			conn := test.RequireGRPCConn(t, world.Start())
			t.Cleanup(func() {
				require.NoError(t, conn.Close())
			})

			client := v1.NewGreeterServiceClient(conn)
			_, err := client.SayHello(t.Context(), &v1.SayHelloRequest{Name: "test"})
			require.Equal(t, codes.Unauthenticated, status.Code(err))

			ctx := meta.AppendToOutgoingContext(t.Context(), grpc.AuthorizationKey, "Bearer "+test.OpaqueToken("stream"))
			_, err = client.SayHello(ctx, &v1.SayHelloRequest{Name: "test"})
			require.NoError(t, err)

			stream, err := client.SayStreamHello(t.Context())
			require.NoError(t, err)
			_, err = test.SendStreamHello(t, stream, "test")
			require.NoError(t, err)
		})
	}
}

func TestConfiguredVerifierLeavesUnmarkedMethodsPublic(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	world := test.NewWorld(t, test.WithWorldGRPCHealth(test.Name.String(), test.StatusURL("200")),
		test.WithWorldOpaqueTokens(t, nil), test.WithWorldLogger(log),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1m", 1)))
	world.Start()

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	header := meta.Map{}
	resp, err := v1.NewGreeterServiceClient(conn).SayHello(t.Context(), &v1.SayHelloRequest{Name: "test"}, grpc.Header(&header))
	require.NoError(t, err)
	require.Equal(t, "Hello test", resp.GetMessage())
	require.NotEmpty(t, header.Get(grpc.RateLimitKey))
	capture.RequireRecordWithMessage(t, "grpc: "+v1.GreeterService_SayHello_FullMethodName)

	_, err = health.NewClient(conn).List(t.Context(), &health.ListRequest{})
	require.NoError(t, err)
}

func TestUnaryHandlerRejectsDeniedAccess(t *testing.T) {
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator("test", nil), test.NewVerifier("test")),
		test.WithWorldAccessPolicy(t, "grpc-other.csv"),
		test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:send")
	world.Start()

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(t.Context(), req)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestUnaryHandlerRejectsUnknownTokenKind(t *testing.T) {
	cfg := test.NewToken()
	require.Nil(t, grpctoken.NewToken(cfg, 255, test.FS, nil, test.Name))

	world := test.NewWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(auth.JWT, test.NewGenerator("test", nil), test.NewVerifier("test")), test.WithWorldGRPC())
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, 255, "greetings:send")
	world.Start()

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
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator("test", nil), test.NewVerifier("test")),
		test.WithWorldAccessPolicy(t, "grpc-stream.csv"), test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:stream")
	world.Start()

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
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator("bob", nil), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:stream")
	world.Start()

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
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator(strings.Empty, nil), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:stream")
	world.Start()

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	_, err := client.SayStreamHello(t.Context())
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestStreamHandlerRejectsMissingClientAuthentication(t *testing.T) {
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, nil, test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:stream")
	world.Start()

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
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator(strings.Empty, test.ErrGenerate), test.NewVerifier("test")),
		test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT, "greetings:stream")
	world.Start()

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	_, err := client.SayStreamHello(t.Context())
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func checkOpaqueAuthentication(t *testing.T, world *test.World) {
	t.Helper()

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
		{"HTTP registry only", test.OpaqueToken("reports"), codes.Unauthenticated},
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
