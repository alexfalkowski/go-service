package http_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/config/options"
	"github.com/alexfalkowski/go-service/v3/config/server"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-service/v3/token/opaque"
	"github.com/alexfalkowski/go-service/v3/transport/http"
	"github.com/stretchr/testify/require"
)

func TestConfigResolvesUnaryAndStreamingTimeoutsIndependently(t *testing.T) {
	cfg := &http.Config{
		Options: options.Map{"read_timeout": "10s", "write_timeout": "20s"},
		Timeout: 5 * time.Second,
	}

	require.Equal(t, 5*time.Second, cfg.GetTimeout())
	require.Equal(t, 10*time.Second, cfg.GetReadTimeout())
	require.Equal(t, 20*time.Second, cfg.GetWriteTimeout())
}

func TestConfigDefaultsTimeoutsIndependently(t *testing.T) {
	var cfg *http.Config

	require.Equal(t, time.DefaultTimeout, cfg.GetTimeout())
	require.Equal(t, time.DefaultTimeout, cfg.GetReadTimeout())
	require.Equal(t, time.DefaultTimeout, cfg.GetWriteTimeout())
}

func TestConfigIsEnabledOnlyWhenPresent(t *testing.T) {
	var omitted *http.Config

	require.False(t, omitted.IsEnabled())
	require.True(t, (&http.Config{}).IsEnabled())
	require.True(t, (&http.Config{Timeout: 5 * time.Second}).IsEnabled())
	require.True(t, (&http.Config{Config: server.Config{}}).IsEnabled())
}

func TestConfigWithoutSharedServerConfigUsesDefaults(t *testing.T) {
	cfg := &http.Config{Timeout: 5 * time.Second}

	require.Equal(t, 5*time.Second, cfg.GetTimeout())
	require.Equal(t, time.DefaultTimeout, cfg.GetReadTimeout())
	require.Equal(t, time.DefaultTimeout, cfg.GetWriteTimeout())
	require.Equal(t, bytes.DefaultSize, cfg.GetMaxReceiveSize())
}

func TestConfigRejectsNegativeUnaryTimeout(t *testing.T) {
	cfg := &http.Config{Config: server.Config{}, Timeout: -time.Second}

	require.Error(t, test.Validator.Struct(cfg))
}

func TestConfigRequiresRegistryForOpaqueRoutes(t *testing.T) {
	for _, kind := range []string{"jwt", "paseto"} {
		t.Run(kind, func(t *testing.T) {
			cfg := test.NewHTTPTransportConfig()
			cfg.Token = test.NewToken(kind)
			require.NoError(t, test.Validator.Struct(cfg))

			cfg.Token.Opaque = test.NewOpaqueClientToken("env:REPORTS_TOKEN").Opaque
			require.Error(t, test.Validator.Struct(cfg))

			cfg.Token.Opaque.Tokens = opaque.Tokens{}
			require.NoError(t, test.Validator.Struct(cfg))
		})
	}
}
