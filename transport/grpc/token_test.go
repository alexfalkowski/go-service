package grpc_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/grpc"
	"github.com/alexfalkowski/go-service/v4/transport/limiter"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/stretchr/testify/require"
)

func TestNewVerifierMapWithoutSharedServerConfig(t *testing.T) {
	verifiers, err := grpc.NewVerifierMap(grpc.TokenParams{Config: &grpc.Config{Timeout: time.Second}})
	require.NoError(t, err)
	require.Nil(t, verifiers)
}

func TestNewServerLimiterWithoutSharedServerConfig(t *testing.T) {
	server, err := grpc.NewServerLimiter(signaltest.NewLifecycle(t), limiter.NewKeyMap(), &grpc.Config{Timeout: time.Second}, nil)

	require.NoError(t, err)
	require.Nil(t, server)
}

func TestNewVerifierMapUsesConfiguredKinds(t *testing.T) {
	cfg := test.NewGRPCTransportConfig()
	cfg.Token = test.NewToken()
	verifiers, err := grpc.NewVerifierMap(grpc.TokenParams{Config: cfg, FS: test.FS, ID: uuid.NewGenerator(), Name: test.Name})
	require.NoError(t, err)

	require.Len(t, verifiers, 2)
	require.NotNil(t, verifiers[auth.JWT])
	require.NotNil(t, verifiers[auth.Paseto])
	require.NotContains(t, verifiers, auth.None)
	require.NotContains(t, verifiers, auth.Opaque)
}
