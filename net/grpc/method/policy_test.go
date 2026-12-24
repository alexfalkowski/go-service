package method_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/method"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/stretchr/testify/require"
)

func TestPolicyOperationService(t *testing.T) {
	policy := method.NewPolicy()
	desc := &grpc.ServiceDesc{
		ServiceName: "greet.v1.GreeterService",
		Methods: []grpc.MethodDesc{
			{MethodName: "SayHello"},
		},
		Streams: []grpc.StreamDesc{
			{StreamName: "SayStreamHello"},
		},
	}

	policy.OperationService(desc)

	require.True(t, policy.IsOperation("/greet.v1.GreeterService/SayHello"))
	require.True(t, policy.IsOperation("/greet.v1.GreeterService/SayStreamHello"))
	require.False(t, policy.IsOperation("/greet.v1.GreeterService/Other"))
}

func TestPolicyServiceAuth(t *testing.T) {
	policy := method.NewPolicy()
	desc := &grpc.ServiceDesc{
		ServiceName: "events.v1.EventsService",
		Methods: []grpc.MethodDesc{
			{MethodName: "Receive"},
		},
		Streams: []grpc.StreamDesc{
			{StreamName: "Subscribe"},
		},
	}

	const receive = "/events.v1.EventsService/Receive"
	const subscribe = "/events.v1.EventsService/Subscribe"

	policy.SetServiceAuth(desc, token.None)
	require.True(t, policy.IsUnauthenticated(receive), "public unary method")
	require.True(t, policy.IsUnauthenticated(subscribe), "public stream")
	require.False(t, policy.IsOperation(receive), "public methods retain normal middleware")

	policy.SetAuth(receive, token.Opaque)
	require.Equal(t, token.Opaque, policy.AuthKind(receive))
	require.False(t, policy.IsUnauthenticated(receive), "method overrides public service")
	require.Equal(t, token.None, policy.AuthKind(subscribe))

	policy.SetServiceAuth(desc, token.JWT)
	require.Equal(t, token.Opaque, policy.AuthKind(receive))
	require.Equal(t, token.JWT, policy.AuthKind(subscribe))
	require.Equal(t, token.Inherit, policy.AuthKind("/events.v1.EventsService/Other"))

	policy.SetAuth(receive, token.Inherit)
	policy.SetAuth(subscribe, token.None)
	policy.SetServiceAuth(desc, token.Paseto)
	require.Equal(t, token.Inherit, policy.AuthKind(receive))
	require.True(t, policy.IsUnauthenticated(subscribe), "public stream overrides protected service")
}

func TestExplicitTokenOverridesOperation(t *testing.T) {
	policy := method.NewPolicy()
	const name = "/events.v1.EventsService/Receive"

	policy.Operation(name)
	policy.SetAuth(name, token.Opaque)
	require.False(t, policy.IsOperation(name), "token required after operation")

	policy.Operation(name)
	require.False(t, policy.IsOperation(name), "operation after token requirement")

	policy.SetAuth(name, token.Inherit)
	require.True(t, policy.IsOperation(name), "restored operation exemption")
}
