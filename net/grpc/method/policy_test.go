package method_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/net/grpc"
	"github.com/alexfalkowski/go-service/v4/net/grpc/method"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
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

	policy.SetServiceAuth(desc, auth.None)
	require.True(t, policy.IsUnauthenticated(receive), "public unary method")
	require.True(t, policy.IsUnauthenticated(subscribe), "public stream")
	require.False(t, policy.IsOperation(receive), "public methods retain normal middleware")

	policy.SetAuth(receive, auth.Opaque, "events:receive", "ignored")
	require.Equal(t, auth.Opaque, policy.AuthKind(receive))
	require.False(t, policy.IsUnauthenticated(receive), "method overrides public service")
	require.Equal(t, auth.None, policy.AuthKind(subscribe))

	policy.SetServiceAuth(desc, auth.JWT, "events:read", "ignored")
	require.Equal(t, auth.Opaque, policy.AuthKind(receive))
	require.Equal(t, auth.JWT, policy.AuthKind(subscribe))
	require.Equal(t, "events:receive", policy.Permission(receive))
	require.Equal(t, "events:read", policy.Permission(subscribe))
	require.Equal(t, auth.None, policy.AuthKind("/events.v1.EventsService/Other"))

	policy.SetAuth(receive, auth.None)
	policy.SetAuth(subscribe, auth.None)
	policy.SetServiceAuth(desc, auth.Paseto, "events:read")
	require.Equal(t, auth.None, policy.AuthKind(receive))
	require.Empty(t, policy.Permission(receive))
	require.Empty(t, policy.Permission(subscribe))
	require.True(t, policy.IsUnauthenticated(subscribe), "public stream overrides protected service")
}

func TestExplicitTokenOverridesOperation(t *testing.T) {
	policy := method.NewPolicy()
	const name = "/events.v1.EventsService/Receive"

	policy.Operation(name)
	policy.SetAuth(name, auth.Opaque, "events:receive")
	require.False(t, policy.IsOperation(name), "token required after operation")

	policy.Operation(name)
	require.False(t, policy.IsOperation(name), "operation after token requirement")

	policy.SetAuth(name, auth.None)
	require.True(t, policy.IsOperation(name), "restored operation exemption")
}

func TestPolicyRegistersMethodsWithoutPermissions(t *testing.T) {
	const name = "/events.v1.EventsService/Receive"
	desc := &grpc.ServiceDesc{
		ServiceName: "events.v1.EventsService",
		Methods:     []grpc.MethodDesc{{MethodName: "Receive"}},
	}
	for _, tt := range []struct {
		name        string
		kind        auth.Kind
		permissions []string
	}{
		{"public with permission", auth.None, []string{"events:read"}},
		{"protected without permission", auth.JWT, nil},
		{"blank permission", auth.Opaque, []string{" ", "events:read"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			policy := method.NewPolicy()
			policy.SetServiceAuth(desc, tt.kind, tt.permissions...)
			require.Equal(t, tt.kind, policy.AuthKind(name))
			require.Empty(t, policy.Permission(name))

			policy.SetServiceAuth(desc, auth.Paseto, "events:read")
			policy.SetAuth(name, tt.kind, tt.permissions...)
			require.Equal(t, tt.kind, policy.AuthKind(name))
			require.Empty(t, policy.Permission(name))
		})
	}
}
