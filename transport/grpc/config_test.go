package grpc_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/config/server"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/grpc"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
	"github.com/stretchr/testify/require"
)

func TestConfigResolvesUnaryTimeout(t *testing.T) {
	cfg := &grpc.Config{Config: server.Config{}, Timeout: 5 * time.Second}

	require.Equal(t, 5*time.Second, cfg.GetTimeout())
}

func TestConfigDefaultsUnaryTimeout(t *testing.T) {
	var cfg *grpc.Config

	require.Equal(t, time.DefaultTimeout, cfg.GetTimeout())
}

func TestConfigIsEnabledOnlyWhenPresent(t *testing.T) {
	var omitted *grpc.Config

	require.False(t, omitted.IsEnabled())
	require.True(t, (&grpc.Config{}).IsEnabled())
	require.True(t, (&grpc.Config{Timeout: 5 * time.Second}).IsEnabled())
	require.True(t, (&grpc.Config{Config: server.Config{}}).IsEnabled())
}

func TestConfigRejectsNegativeUnaryTimeout(t *testing.T) {
	cfg := &grpc.Config{Config: server.Config{}, Timeout: -time.Second}

	require.Error(t, test.Validator.Struct(cfg))
}

func TestConfigRequiresRegistryForOpaqueMethods(t *testing.T) {
	cfg := test.NewGRPCTransportConfig()
	cfg.Token = test.NewToken()
	require.NoError(t, test.Validator.Struct(cfg))

	cfg.Token.Opaque = test.NewOpaqueClientToken("env:REPORTS_TOKEN").Opaque
	require.Error(t, test.Validator.Struct(cfg))

	cfg.Token.Opaque.Registry = &opaque.RegistryConfig{Kind: "csv", Source: "env:REPORTS_TOKENS"}
	require.NoError(t, test.Validator.Struct(cfg))
}
