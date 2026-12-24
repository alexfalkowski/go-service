package http_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/id/uuid"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/time"
	transporthttp "github.com/alexfalkowski/go-service/v3/transport/http"
	"github.com/alexfalkowski/go-service/v3/transport/http/token"
	"github.com/alexfalkowski/go-service/v3/transport/limiter"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/stretchr/testify/require"
)

func TestNewTokenDisabled(t *testing.T) {
	for _, cfg := range []*transporthttp.Config{nil, test.NewHTTPTransportConfig(), {Timeout: time.Second}} {
		tokens := transporthttp.NewTokenMap(transporthttp.TokenParams{Config: cfg})
		require.Nil(t, tokens)
		require.Nil(t, transporthttp.NewToken(cfg, tokens))
		require.Nil(t, transporthttp.NewVerifierMap(tokens, nil))
	}
}

func TestNewTokenUsesConfiguredTokenSettings(t *testing.T) {
	cfg := test.NewHTTPTransportConfig()
	cfg.Token = test.NewToken("jwt")
	tokens := transporthttp.NewTokenMap(transporthttp.TokenParams{Config: cfg, FS: test.FS, ID: uuid.NewGenerator(), Name: test.Name})

	for _, tt := range []struct {
		name string
		kind http.AuthKind
	}{
		{"jwt", http.AuthJWT},
		{"paseto", http.AuthPaseto},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg.Token.Kind = tt.name
			tkn := transporthttp.NewToken(cfg, tokens)
			require.NotNil(t, tkn)
			verifiers := transporthttp.NewVerifierMap(tokens, token.NewVerifier(tkn))
			require.Len(t, verifiers, 3)
			require.NotContains(t, verifiers, http.AuthOpaque)
			require.Same(t, tkn, token.NewGenerator(tkn))
			require.Same(t, tkn, verifiers[http.AuthDefault])
			require.Same(t, tkn, verifiers[tt.kind])
		})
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
