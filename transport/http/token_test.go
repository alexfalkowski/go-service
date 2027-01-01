package http_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	transporthttp "github.com/alexfalkowski/go-service/v4/transport/http"
	"github.com/alexfalkowski/go-service/v4/transport/limiter"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/stretchr/testify/require"
)

func TestNewVerifierMapDisabled(t *testing.T) {
	for _, cfg := range []*transporthttp.Config{nil, test.NewHTTPTransportConfig(), {Timeout: time.Second}} {
		verifiers, err := transporthttp.NewVerifierMap(transporthttp.TokenParams{Config: cfg})
		require.NoError(t, err)
		require.Nil(t, verifiers)
	}
}

func TestNewServerLimiter(t *testing.T) {
	cfg := test.NewHTTPTransportConfig()
	cfg.Limiter = test.NewLimiterConfig("user-agent", "1s", 1)

	server, err := transporthttp.NewServerLimiter(signaltest.NewLifecycle(t), limiter.NewKeyMap(), cfg)

	require.NoError(t, err)
	require.NotNil(t, server)
}

func TestNewServerLimiterWithoutSharedServerConfig(t *testing.T) {
	server, err := transporthttp.NewServerLimiter(signaltest.NewLifecycle(t), limiter.NewKeyMap(), &transporthttp.Config{Timeout: time.Second})

	require.NoError(t, err)
	require.Nil(t, server)
}

func TestNewServerLimiterDisabled(t *testing.T) {
	server, err := transporthttp.NewServerLimiter(signaltest.NewLifecycle(t), limiter.NewKeyMap(), nil)

	require.NoError(t, err)
	require.Nil(t, server)
}

func TestNewVerifierMapUsesConfiguredKinds(t *testing.T) {
	cfg := test.NewHTTPTransportConfig()
	cfg.Token = test.NewToken()
	verifiers, err := transporthttp.NewVerifierMap(transporthttp.TokenParams{Config: cfg, FS: test.FS, ID: uuid.NewGenerator(), Name: test.Name})
	require.NoError(t, err)

	require.Len(t, verifiers, 2)
	require.NotNil(t, verifiers[auth.JWT])
	require.NotNil(t, verifiers[auth.Paseto])
	require.NotContains(t, verifiers, auth.None)
	require.NotContains(t, verifiers, auth.Opaque)
}
