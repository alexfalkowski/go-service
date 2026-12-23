package logger_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	v1 "github.com/alexfalkowski/go-service/v3/internal/test/greet/v1"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/health"
	"github.com/alexfalkowski/go-service/v3/net/grpc/method"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/time"
	grpclogger "github.com/alexfalkowski/go-service/v3/transport/grpc/telemetry/logger"
	"github.com/stretchr/testify/require"
)

func TestServerUnaryInterceptorLogs(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	interceptor := grpclogger.NewServer(method.NewPolicy(), log).UnaryInterceptor()

	resp, err := interceptor(t.Context(), nil, &grpc.UnaryServerInfo{FullMethod: "/greet.v1.GreeterService/SayHello"}, func(ctx context.Context, _ any) (any, error) {
		logger.Increment(ctx, "items")
		return "ok", nil
	})

	require.NoError(t, err)
	require.Equal(t, "ok", resp)
	require.Contains(t, logs.String(), `"level":"INFO"`)
	require.Contains(t, logs.String(), `"msg":"grpc: /greet.v1.GreeterService/SayHello"`)
	require.Contains(t, logs.String(), `"system":"grpc"`)
	require.Contains(t, logs.String(), `"service":"greet.v1.GreeterService"`)
	require.Contains(t, logs.String(), `"method":"SayHello"`)
	require.Contains(t, logs.String(), `"code":"OK"`)
	require.Contains(t, logs.String(), `"items":1`)
}

func TestServerUnaryInterceptorLogsSafeErrorCause(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	interceptor := grpclogger.NewServer(method.NewPolicy(), log).UnaryInterceptor()

	_, err := interceptor(t.Context(), nil, &grpc.UnaryServerInfo{FullMethod: "/greet.v1.GreeterService/SayHello"}, func(context.Context, any) (any, error) {
		return nil, status.SafeError(codes.Unauthenticated, errors.New("jwt: signature invalid"))
	})

	require.Error(t, err)
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	// Operator logs must surface the real cause so auth failures can be actioned.
	require.Contains(t, logs.String(), "jwt: signature invalid")
	require.Contains(t, logs.String(), `"code":"Unauthenticated"`)

	// The client-visible wire message stays the safe message.
	s, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, "grpc: unauthenticated", s.Message())
}

func TestServerUnaryInterceptorSkipsOperationMethod(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	policy := method.NewPolicy()
	policy.Operation(health.CheckFullMethodName)
	interceptor := grpclogger.NewServer(policy, log).UnaryInterceptor()
	called := false

	resp, err := interceptor(t.Context(), nil, &grpc.UnaryServerInfo{FullMethod: health.CheckFullMethodName}, func(context.Context, any) (any, error) {
		called = true
		return "ok", nil
	})

	require.NoError(t, err)
	require.Equal(t, "ok", resp)
	require.True(t, called)
	require.Empty(t, logs.String())
}

func TestServerUnaryInterceptorSkipsExcludedRequest(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	interceptor := grpclogger.NewServer(method.NewPolicy(), log).UnaryInterceptor()
	ctx := telemetry.WithRequestExcluded(t.Context())
	info := &grpc.UnaryServerInfo{FullMethod: "/greet.v1.GreeterService/SayHello"}

	resp, err := interceptor(ctx, nil, info, func(context.Context, any) (any, error) {
		return "ok", nil
	})

	require.NoError(t, err)
	require.Equal(t, "ok", resp)
	require.Empty(t, logs.String())
}

func TestServerStreamInterceptorLogs(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	interceptor := grpclogger.NewServer(method.NewPolicy(), log).StreamInterceptor()
	stream := &test.MetaServerStream{Ctx: t.Context()}

	err := interceptor(nil, stream, &grpc.StreamServerInfo{FullMethod: "/greet.v1.GreeterService/SayStreamHello"}, func(_ any, stream grpc.ServerStream) error {
		logger.Increment(stream.Context(), "items")
		return status.Error(codes.NotFound, "missing")
	})

	require.Error(t, err)
	require.Equal(t, codes.NotFound, status.Code(err))
	require.Contains(t, logs.String(), `"level":"WARN"`)
	require.Contains(t, logs.String(), `"msg":"grpc: /greet.v1.GreeterService/SayStreamHello"`)
	require.Contains(t, logs.String(), `"system":"grpc"`)
	require.Contains(t, logs.String(), `"service":"greet.v1.GreeterService"`)
	require.Contains(t, logs.String(), `"method":"SayStreamHello"`)
	require.Contains(t, logs.String(), `"code":"NotFound"`)
	require.Contains(t, logs.String(), `"items":1`)
	require.Contains(t, logs.String(), `"error":"rpc error: code = NotFound desc = missing"`)
}

func TestServerStreamInterceptorSkipsExcludedRequest(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	interceptor := grpclogger.NewServer(method.NewPolicy(), log).StreamInterceptor()
	stream := &test.MetaServerStream{Ctx: telemetry.WithRequestExcluded(t.Context())}
	info := &grpc.StreamServerInfo{FullMethod: "/greet.v1.GreeterService/SayStreamHello"}

	err := interceptor(nil, stream, info, func(any, grpc.ServerStream) error {
		return test.ErrInvalid
	})

	require.ErrorIs(t, err, test.ErrInvalid)
	require.Empty(t, logs.String())
}

func TestClientUnaryInterceptorLogsRequests(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	interceptor := grpclogger.NewClient(log).UnaryInterceptor()
	conn, err := grpc.NewClient("passthrough:///backend", grpc.WithTransportCredentials(grpc.NewInsecureCredentials()))
	require.NoError(t, err)
	defer func() {
		require.NoError(t, conn.Close())
	}()

	invoke := func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error {
		return status.Error(codes.Unavailable, "unavailable")
	}
	const method = "/greet.v1.GreeterService/SayHello"
	ctx := telemetry.WithRequestExcluded(t.Context())
	err = interceptor(ctx, method, nil, nil, conn, invoke)
	require.Equal(t, codes.Unavailable, status.Code(err), "excluded unary call still runs")
	require.Empty(t, logs.String(), "excluded unary call logs")

	err = interceptor(t.Context(), method, nil, nil, conn, invoke)

	require.Error(t, err)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Contains(t, logs.String(), `"level":"ERROR"`)
	require.Contains(t, logs.String(), `"msg":"grpc: passthrough:///backend/greet.v1.GreeterService/SayHello"`)
	require.Contains(t, logs.String(), `"system":"grpc"`)
	require.Contains(t, logs.String(), `"service":"greet.v1.GreeterService"`)
	require.Contains(t, logs.String(), `"method":"SayHello"`)
	require.Contains(t, logs.String(), `"code":"Unavailable"`)
	require.Contains(t, logs.String(), `"error":"rpc error: code = Unavailable desc = unavailable"`)

	logs.Reset()
	ctx, job := log.Start(t.Context(), "load")
	err = interceptor(ctx, method, nil, nil, conn, invoke)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Empty(t, logs.String())
	job.End()
	require.Contains(t, logs.String(), `"msg":"load"`)
	require.Contains(t, logs.String(), `"grpc":{`)
	require.Contains(t, logs.String(), `"calls":1`)
	require.Contains(t, logs.String(), `"errors":1`)
	require.NotContains(t, logs.String(), conn.Target())
	require.NotContains(t, logs.String(), method)
	require.NotContains(t, logs.String(), codes.Unavailable.String())
}

func TestClientStreamInterceptorLogs(t *testing.T) {
	log, logs := test.NewBufferedJSONLogger()
	interceptor := grpclogger.NewClient(log).StreamInterceptor()
	conn, err := grpc.NewClient("passthrough:///backend", grpc.WithTransportCredentials(grpc.NewInsecureCredentials()))
	require.NoError(t, err)
	defer func() {
		require.NoError(t, conn.Close())
	}()

	streamer := func(context.Context, *grpc.StreamDesc, *grpc.ClientConn, string, ...grpc.CallOption) (grpc.ClientStream, error) {
		return nil, status.Error(codes.InvalidArgument, "invalid")
	}

	const method = "/greet.v1.GreeterService/SayStreamHello"
	desc := &grpc.StreamDesc{ServerStreams: true}
	ctx := telemetry.WithRequestExcluded(t.Context())
	stream, err := interceptor(ctx, desc, conn, method, streamer)
	require.Nil(t, stream)
	require.Equal(t, codes.InvalidArgument, status.Code(err), "excluded stream preserves the opening error")
	require.Empty(t, logs.String(), "excluded stream logs")

	stream, err = interceptor(t.Context(), desc, conn, method, streamer)

	require.Nil(t, stream)
	require.Error(t, err)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Contains(t, logs.String(), `"level":"WARN"`)
	require.Contains(t, logs.String(), `"msg":"grpc: passthrough:///backend/greet.v1.GreeterService/SayStreamHello"`)
	require.Contains(t, logs.String(), `"system":"grpc"`)
	require.Contains(t, logs.String(), `"service":"greet.v1.GreeterService"`)
	require.Contains(t, logs.String(), `"method":"SayStreamHello"`)
	require.Contains(t, logs.String(), `"code":"InvalidArgument"`)
	require.Contains(t, logs.String(), `"error":"rpc error: code = InvalidArgument desc = invalid"`)
}

func TestClientStreamInterceptorLogsTerminalStatus(t *testing.T) {
	tests := []struct {
		name  string
		input string
		quota uint64
		code  codes.Code
		level logger.Level
	}{
		{name: "EOF", input: "test", code: codes.OK, level: logger.LevelInfo},
		{name: "server error", input: "panic", code: codes.Internal, level: logger.LevelError},
		{name: "oversized request", input: strings.Repeat("a", 256), code: codes.ResourceExhausted, level: logger.LevelWarn},
		{name: "local send rejection", input: "test", quota: 1, code: codes.ResourceExhausted, level: logger.LevelWarn},
		{name: "local receive rejection", input: "test", quota: 2, code: codes.ResourceExhausted, level: logger.LevelWarn},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log, capture := test.NewCaptureLogger()
			cfg := test.NewInsecureTransportConfig()
			cfg.GRPC.MaxReceiveSize = 64
			opts := []test.WorldOption{test.WithWorldTransportConfig(cfg), test.WithWorldGRPC(), test.WithWorldLogger(log)}
			if tt.quota > 0 {
				opts = append(opts, test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", tt.quota)))
			}
			world := test.NewStartedWorld(t, opts...)
			conn := test.RequireGRPCConn(t, world)
			t.Cleanup(func() {
				require.NoError(t, conn.Close())
			})

			ctx, cancel := test.Timeout(t.Context())
			defer cancel()
			stream, err := v1.NewGreeterServiceClient(conn).SayStreamHello(ctx)
			require.NoError(t, err)

			_, err = test.SendStreamHello(t, stream, tt.input)
			require.Equal(t, tt.code, status.Code(err))
			require.Equal(t, tt.quota > 0, status.IsLocalError(err), "local rejection")
			if tt.code == codes.OK {
				_, err = stream.Recv()
				require.ErrorIs(t, err, io.EOF)
			}

			requireStreamClientLog(t, capture, conn.Target(), tt.level, tt.code)
		})
	}
}

func TestStandaloneClientUsesRPCTrace(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	world := test.NewStartedWorld(t, test.WithWorldGRPC(), test.WithWorldLogger(log))
	exporter := test.EnableSpanExporter(t)
	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })

	_, err := v1.NewGreeterServiceClient(conn).SayHello(t.Context(), &v1.SayHelloRequest{Name: "test"})
	require.NoError(t, err)

	spans := exporter.Spans()
	require.Len(t, spans, 1)
	record := capture.RequireRecordWithMessage(t, "grpc: "+conn.Target()+v1.GreeterService_SayHello_FullMethodName)
	require.Equal(t, spans[0].SpanContext().TraceID().String(), record.Attrs["trace_id"].String())
	require.Equal(t, spans[0].SpanContext().SpanID().String(), record.Attrs["span_id"].String())
}

func TestClientWithSamplingDisabled(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldGRPC(), test.WithWorldSampler(&tracer.SamplerConfig{Kind: "always_off"}))
	log, capture := test.NewCaptureLogger()
	world.Client.Logger = log
	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	client := v1.NewGreeterServiceClient(conn)

	_, err := client.SayHello(t.Context(), &v1.SayHelloRequest{Name: "test"})
	require.NoError(t, err)
	stream, err := client.SayStreamHello(t.Context())
	require.NoError(t, err)
	_, err = test.SendStreamHello(t, stream, "test")
	require.NoError(t, err)
	_, err = stream.Recv()
	require.ErrorIs(t, err, io.EOF)
	require.Empty(t, capture.Snapshot())

	_, err = client.SayHello(t.Context(), &v1.SayHelloRequest{Name: "panic"})
	require.Equal(t, codes.Internal, status.Code(err))
	record := capture.RequireSingleRecord(t)
	require.Equal(t, logger.LevelError, record.Level)
	require.Contains(t, record.Attrs, "trace_id")

	parent := test.WithSampledRemoteParent(t.Context())
	_, err = client.SayHello(parent, &v1.SayHelloRequest{Name: "test"})
	require.NoError(t, err)
	records := capture.Snapshot()
	require.Len(t, records, 2)
	require.Equal(t, tracer.SpanContextFromContext(parent).SpanID().String(), records[1].Attrs["span_id"].String())
}

func TestCanceledStreamContributesBeforeCallerEnds(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldGRPC())
	conn := test.RequireGRPCConn(t, world)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	log, capture := test.NewCaptureLogger()
	parent, job := log.Start(t.Context(), "caller")
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	finished := make(chan error, 1)
	opts := []grpc.CallOption{grpc.OnFinish(func(err error) {
		job.End()
		finished <- err
	})}
	desc := &v1.GreeterService_ServiceDesc.Streams[0]
	method := v1.GreeterService_SayStreamHello_FullMethodName
	other, stop := context.WithCancel(t.Context())
	defer stop()
	_, err := conn.NewStream(other, desc, method, opts[:0]...)
	require.NoError(t, err)
	_, err = conn.NewStream(ctx, desc, method, opts...)
	require.NoError(t, err)

	cancel()
	select {
	case err := <-finished:
		require.Equal(t, codes.Canceled, status.Code(err))
	case <-time.After(time.Second):
		require.FailNow(t, "stream did not finish after cancellation")
	}

	fields := capture.RequireSingleRecord(t).Group("grpc")
	require.Len(t, fields, 3)
	require.Equal(t, int64(1), fields["calls"].Int64())
	require.Equal(t, int64(1), fields["errors"].Int64())
	require.Contains(t, fields, "duration")
}

func TestCodeToLevelMapsStatusCodeToLogLevel(t *testing.T) {
	tests := []struct {
		name  string
		level logger.Level
		code  codes.Code
	}{
		{name: "ok", code: codes.OK, level: logger.LevelInfo},
		{name: "warn", code: codes.InvalidArgument, level: logger.LevelWarn},
		{name: "error", code: codes.DeadlineExceeded, level: logger.LevelError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.level, grpclogger.CodeToLevel(tt.code))
		})
	}
}

func requireStreamClientLog(t *testing.T, capture *test.CaptureHandler, target string, level logger.Level, code codes.Code) {
	t.Helper()

	message := "grpc: " + target + v1.GreeterService_SayStreamHello_FullMethodName
	record := capture.RequireRecordWithMessage(t, message)
	require.Equal(t, level, record.Level)
	require.Equal(t, "grpc", record.Attrs["system"].String())
	require.Equal(t, "greet.v1.GreeterService", record.Attrs["service"].String())
	require.Equal(t, "SayStreamHello", record.Attrs["method"].String())
	require.Equal(t, code.String(), record.Attrs["code"].String())
	if code == codes.OK {
		require.NotContains(t, record.Attrs, "error")
	} else {
		require.Contains(t, record.Attrs, "error")
	}
}
