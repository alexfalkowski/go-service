package grpc_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/id/uuid"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/alexfalkowski/go-service/v3/transport/grpc"
	"github.com/alexfalkowski/go-service/v3/transport/limiter"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/stretchr/testify/require"
)

func TestNewTokenWithoutSharedServerConfig(t *testing.T) {
	tkn := grpc.NewToken(grpc.TokenParams{Config: &grpc.Config{Timeout: time.Second}})
	require.Nil(t, tkn)
}

func TestNewServerLimiterWithoutSharedServerConfig(t *testing.T) {
	server, err := grpc.NewServerLimiter(signaltest.NewLifecycle(t), limiter.NewKeyMap(), &grpc.Config{Timeout: time.Second}, nil)

	require.NoError(t, err)
	require.Nil(t, server)
}

func TestNewTokenUsesDefaultConfiguration(t *testing.T) {
	cfg := test.NewGRPCTransportConfig()
	params := grpc.TokenParams{Config: cfg, FS: test.FS, ID: uuid.NewGenerator(), Name: test.Name}
	require.Nil(t, grpc.NewToken(params))

	cfg.Token = test.NewToken("paseto")
	tkn := grpc.NewToken(params)
	require.NotNil(t, tkn)
	verifiers := grpc.NewVerifierMap(params, tkn)
	require.Same(t, tkn, verifiers[token.Paseto])
	require.NotContains(t, verifiers, token.Inherit)
	require.Contains(t, verifiers, token.JWT)

	cfg.Token.Kind = "unknown"
	require.Nil(t, grpc.NewToken(params))
}
