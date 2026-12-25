package grpc_test

import (
	"strconv"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	v1 "github.com/alexfalkowski/go-service/v4/internal/test/greet/v1"
	"github.com/alexfalkowski/go-service/v4/net/grpc"
	"github.com/alexfalkowski/go-service/v4/net/grpc/codes"
	grpcmeta "github.com/alexfalkowski/go-service/v4/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v4/net/grpc/method"
	"github.com/alexfalkowski/go-service/v4/net/grpc/status"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	grpclimiter "github.com/alexfalkowski/go-service/v4/transport/grpc/limiter"
	"github.com/alexfalkowski/go-service/v4/transport/limiter"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/stretchr/testify/require"
)

func TestServerLimiterUnary(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 0)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}
	header := grpcmeta.Map{}

	_, err := client.SayHello(t.Context(), req, grpc.Header(&header))
	require.NoError(t, err)
	require.NotEmpty(t, header.Get(grpc.RateLimitKey))
	require.NotEmpty(t, header.Get(grpc.RateLimitPolicyKey))

	rejectedHeader := grpcmeta.Map{}
	_, err = client.SayHello(t.Context(), req, grpc.Header(&rejectedHeader))
	require.Error(t, err)
	require.False(t, status.IsLocalError(err))
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	require.NotEmpty(t, rejectedHeader.Get(grpc.RateLimitKey))
	require.NotEmpty(t, rejectedHeader.Get(grpc.RateLimitPolicyKey))
	requireRetryInfo(t, err, time.Second)
}

func TestServerLimiterStream(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 3)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	require.NoError(t, sayStreamHello(t, client))
	err := sayStreamHello(t, client)
	require.Error(t, err)
	require.False(t, status.IsLocalError(err))
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	requireRetryInfo(t, err, time.Second)
}

func TestServerLimiterMatchesFullMethod(t *testing.T) {
	cfg := test.NewLimiterConfig("user-agent", "1h", 10)
	cfg.Paths = map[string]limiter.PathConfig{
		v1.GreeterService_SayHello_FullMethodName:       {Tokens: new(uint64(1)), Interval: new(time.Minute)},
		v1.GreeterService_SayStreamHello_FullMethodName: {Tokens: new(uint64(3))},
	}
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldServerLimiter(cfg), test.WithWorldGRPC())
	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}
	header := grpcmeta.Map{}
	_, err := client.SayHello(t.Context(), req, grpc.Header(&header))
	require.NoError(t, err)
	require.Equal(t, []string{`"default";q=1;w=60`}, header.Get(grpc.RateLimitPolicyKey))

	_, err = client.SayHello(t.Context(), req)
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	requireRetryInfo(t, err, time.Minute)

	require.NoError(t, sayStreamHello(t, client))
	err = sayStreamHello(t, client)
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	requireRetryInfo(t, err, time.Hour)
}

func TestServerLimiterStreamHeader(t *testing.T) {
	limiter, err := grpclimiter.NewServer(signaltest.NewLifecycle(t), limiter.NewKeyMap(), test.NewLimiterConfig("user-agent", "1s", 0), method.NewPolicy())
	require.NoError(t, err)
	ctx := grpcmeta.WithAttributes(t.Context(), grpcmeta.WithUserAgent(grpcmeta.String("test-agent")))
	interceptor := limiter.StreamInterceptor()

	allowed := &test.MetaServerStream{Ctx: ctx}
	err = interceptor(nil, allowed, &grpc.StreamServerInfo{FullMethod: "/greet.v1.GreeterService/SayStreamHello"}, func(any, grpc.ServerStream) error {
		return nil
	})
	require.NoError(t, err)
	require.NotEmpty(t, allowed.Header.Get(grpc.RateLimitKey))
	require.NotEmpty(t, allowed.Header.Get(grpc.RateLimitPolicyKey))

	rejected := &test.MetaServerStream{Ctx: ctx}
	err = interceptor(nil, rejected, &grpc.StreamServerInfo{FullMethod: "/greet.v1.GreeterService/SayStreamHello"}, func(any, grpc.ServerStream) error {
		return nil
	})
	require.Error(t, err)
	require.False(t, status.IsLocalError(err))
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	require.NotEmpty(t, rejected.Header.Get(grpc.RateLimitKey))
	require.NotEmpty(t, rejected.Header.Get(grpc.RateLimitPolicyKey))
	requireRetryInfo(t, err, time.Second)
}

func TestServerLimiterStreamHeaderNotDuplicated(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 10)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	stream, err := client.SayStreamHello(t.Context())
	require.NoError(t, err)

	_, err = test.SendStreamHello(t, stream, "test")
	require.NoError(t, err)

	header, err := stream.Header()
	require.NoError(t, err)
	require.Len(t, header.Get(grpc.RateLimitKey), 1)
	require.Len(t, header.Get(grpc.RateLimitPolicyKey), 1)
}

func TestClientLimiterRejectsExcessUnaryRequests(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", 0)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, _ = client.SayHello(t.Context(), req)
	_, err := client.SayHello(t.Context(), req)
	require.Error(t, err)
	require.True(t, status.IsLocalError(err))
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestClientLimiterStream(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", 3)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	_ = sayStreamHello(t, client)
	err := sayStreamHello(t, client)
	require.Error(t, err)
	require.True(t, status.IsLocalError(err))
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestClientLimiterStreamRecvRejected(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", 2)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	log, capture := test.NewCaptureLogger()
	ctx, job := log.Start(t.Context(), "caller")
	client := v1.NewGreeterServiceClient(conn)
	stream, err := client.SayStreamHello(ctx)
	require.NoError(t, err)
	require.NoError(t, stream.Send(&v1.SayStreamHelloRequest{Name: "test"}))

	_, err = stream.Recv()
	require.Error(t, err)
	require.True(t, status.IsLocalError(err))
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	require.ErrorIs(t, stream.Context().Err(), context.Canceled)

	job.End()
	fields := capture.RequireSingleRecord(t).Group("grpc")
	require.Equal(t, int64(1), fields["calls"].Int64())
	require.Equal(t, int64(1), fields["errors"].Int64())
}

func TestClientLimiterStreamSendRejected(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", 1)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	stream, err := client.SayStreamHello(t.Context())
	require.NoError(t, err)

	err = stream.Send(&v1.SayStreamHelloRequest{Name: "test"})
	require.Error(t, err)
	require.True(t, status.IsLocalError(err))
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	require.ErrorIs(t, stream.Context().Err(), context.Canceled)
}

func TestExplicitMethodLimitsVerifiedSubjectsBeforeAccess(t *testing.T) {
	world := test.NewWorld(t, test.WithWorldGRPC(), test.WithWorldTransportConfig(test.NewOpaqueConfig(t).Transport),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-id", "1m", 1)),
		test.WithWorldAccessPolicy(t, "p, reporting, grpc:/greet.v1.GreeterService/SayHello, invoke"))
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.Opaque)
	conn := test.RequireGRPCConn(t, world.Start())
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})
	client := v1.NewGreeterServiceClient(conn)

	for _, tt := range []struct {
		id   string
		code codes.Code
	}{
		{"other", codes.PermissionDenied},
		{"stream", codes.OK},
		{"other", codes.ResourceExhausted},
		{"stream", codes.ResourceExhausted},
	} {
		ctx := grpcmeta.AppendToOutgoingContext(t.Context(), grpc.AuthorizationKey, "Bearer "+test.OpaqueToken(tt.id))
		_, err := client.SayHello(ctx, &v1.SayHelloRequest{Name: "test"})
		require.Equal(t, tt.code, status.Code(err), "token %s", tt.id)
	}
}

func TestServerLimiterUsesVerifiedUserIDUnary(t *testing.T) {
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-id", "1s", 0)),
		test.WithWorldToken(auth.JWT, &test.SequenceGenerator{}, test.AcceptingVerifier{}),
		test.WithWorldAccessPolicy(t, "p, test, grpc:/greet.v1.GreeterService/SayHello, invoke"), test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT)
	world.Start()

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(t.Context(), req)
	require.NoError(t, err)

	_, err = client.SayHello(t.Context(), req)
	require.Error(t, err)
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestServerLimiterUsesVerifiedUserIDStream(t *testing.T) {
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-id", "1s", 3)),
		test.WithWorldToken(auth.JWT, &test.SequenceGenerator{}, test.AcceptingVerifier{}),
		test.WithWorldAccessPolicy(t, "p, test, grpc:/greet.v1.GreeterService/SayStreamHello, invoke"), test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT)
	world.Start()

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	require.NoError(t, sayStreamHello(t, client))
	err := sayStreamHello(t, client)
	require.Error(t, err)
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestLimiterAllowsUnlimitedUnaryRequests(t *testing.T) {
	cfg := test.NewLimiterConfig("user-agent", "1s", 10)
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldClientLimiter(cfg),
		test.WithWorldServerLimiter(cfg),
		test.WithWorldGRPC(),
	)

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(t.Context(), req)
	require.NoError(t, err)
}

func TestLimiterUsesAuthenticatedPrincipal(t *testing.T) {
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 10)),
		test.WithWorldToken(auth.JWT, test.NewGenerator("bob", nil), test.NewVerifier("bob")),
		test.WithWorldAccessPolicy(t, "p, test, grpc:/greet.v1.GreeterService/SayHello, invoke"), test.WithWorldGRPC(),
	)
	world.GRPCMethodPolicy.SetServiceAuth(&v1.GreeterService_ServiceDesc, auth.JWT)
	world.Start()

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	var err error
	for i := range 10 {
		t.Run("attempt-"+strconv.Itoa(i+1), func(t *testing.T) {
			_, err = client.SayHello(t.Context(), req)
		})
	}
	require.NoError(t, err)
}

func TestServerClosedLimiterUnary(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 10)), test.WithWorldGRPC())

	require.NoError(t, world.Server.GRPCLimiter.Close(t.Context()))

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	_, err := client.SayHello(t.Context(), req)
	require.Error(t, err)
	require.Equal(t, codes.Internal, status.Code(err))
}

func TestClientClosedLimiterUnary(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", 10)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	req := &v1.SayHelloRequest{Name: "test"}

	require.NoError(t, world.Client.GRPCLimiter.Close(t.Context()))

	_, err := client.SayHello(t.Context(), req)
	require.Error(t, err)
	require.Equal(t, codes.Internal, status.Code(err))
}

func TestClientClosedLimiterStreamOpen(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", 10)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)

	require.NoError(t, world.Client.GRPCLimiter.Close(t.Context()))

	_, err := client.SayStreamHello(t.Context())
	require.Error(t, err)
	require.True(t, status.IsLocalError(err))
	require.Equal(t, codes.Internal, status.Code(err))
}

func TestClientClosedLimiterStreamSend(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", 10)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	stream, err := client.SayStreamHello(t.Context())
	require.NoError(t, err)

	require.NoError(t, world.Client.GRPCLimiter.Close(t.Context()))

	err = stream.Send(&v1.SayStreamHelloRequest{Name: "test"})
	require.Error(t, err)
	require.True(t, status.IsLocalError(err))
	require.Equal(t, codes.Internal, status.Code(err))
}

func TestClientClosedLimiterStreamRecv(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", 10)), test.WithWorldGRPC())

	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	client := v1.NewGreeterServiceClient(conn)
	stream, err := client.SayStreamHello(t.Context())
	require.NoError(t, err)
	require.NoError(t, stream.Send(&v1.SayStreamHelloRequest{Name: "test"}))

	require.NoError(t, world.Client.GRPCLimiter.Close(t.Context()))

	_, err = stream.Recv()
	require.Error(t, err)
	require.True(t, status.IsLocalError(err))
	require.Equal(t, codes.Internal, status.Code(err))
}

func requireRetryInfo(t *testing.T, err error, interval time.Duration) {
	t.Helper()

	s, ok := status.FromError(err)
	require.True(t, ok)

	var info *status.RetryInfo
	for _, detail := range s.Details() {
		if retryInfo, ok := detail.(*status.RetryInfo); ok {
			info = retryInfo
		}
	}

	require.NotNil(t, info)

	// The delay must derive from the decision reset window, so it is positive and
	// no larger than the configured limiter interval.
	delay := info.GetRetryDelay().AsDuration()
	require.Positive(t, delay)
	require.LessOrEqual(t, delay, interval.Duration())
}

func sayStreamHello(t *testing.T, client v1.GreeterServiceClient) error {
	t.Helper()

	stream, err := client.SayStreamHello(t.Context())
	if err != nil {
		return err
	}

	_, err = test.SendStreamHello(t, stream, "test")
	return err
}
