package token_test

import (
	"context"
	"testing"

	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/net/grpc"
	"github.com/alexfalkowski/go-service/v4/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v4/transport/grpc/token"
	"github.com/stretchr/testify/require"
)

func TestClientUnaryInterceptorReplacesOutgoingAuthorization(t *testing.T) {
	ctx := meta.NewOutgoingContext(context.Background(), meta.Pairs(grpc.AuthorizationKey, "Bearer stale-token"))
	interceptor := token.NewClient(env.UserID("service-user"), staticTokenGenerator("fresh-token")).UnaryInterceptor()

	err := interceptor(ctx, "/greet.v1.Greeter/SayHello", nil, nil, nil, func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		md, ok := meta.FromOutgoingContext(ctx)
		require.True(t, ok)
		require.Equal(t, []string{"Bearer fresh-token"}, md.Get(grpc.AuthorizationKey))

		return nil
	})
	require.NoError(t, err)
}

func TestClientStreamInterceptorReplacesOutgoingAuthorization(t *testing.T) {
	ctx := meta.NewOutgoingContext(context.Background(), meta.Pairs(grpc.AuthorizationKey, "Bearer stale-token"))
	interceptor := token.NewClient(env.UserID("service-user"), staticTokenGenerator("fresh-token")).StreamInterceptor()
	streamer := func(ctx context.Context, _ *grpc.StreamDesc, _ *grpc.ClientConn, _ string, _ ...grpc.CallOption) (grpc.ClientStream, error) {
		md, ok := meta.FromOutgoingContext(ctx)
		require.True(t, ok)
		require.Equal(t, []string{"Bearer fresh-token"}, md.Get(grpc.AuthorizationKey))

		return nil, nil
	}

	stream, err := interceptor(
		ctx, &grpc.StreamDesc{ServerStreams: true}, nil, "/greet.v1.Greeter/SayStreamHello", streamer,
	)
	require.NoError(t, err)
	require.Nil(t, stream)
}

type staticTokenGenerator string

func (g staticTokenGenerator) Generate(_, _ string) ([]byte, error) {
	return []byte(g), nil
}
