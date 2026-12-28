package http_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/config/options"
	"github.com/alexfalkowski/go-service/v4/config/server"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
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
	require.Zero(t, cfg.GetWriteGrace())

	cfg.Options["write_timeout"] = "0s"
	require.Zero(t, cfg.GetWriteGrace())
}

func TestConfigDefaultsTimeoutsIndependently(t *testing.T) {
	var cfg *http.Config

	require.Equal(t, time.DefaultTimeout, cfg.GetTimeout())
	require.Equal(t, time.DefaultTimeout, cfg.GetWriteGrace())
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
	require.Equal(t, time.DefaultTimeout, cfg.GetWriteGrace())
	require.Equal(t, time.DefaultTimeout, cfg.GetReadTimeout())
	require.Equal(t, time.DefaultTimeout, cfg.GetWriteTimeout())
	require.Equal(t, bytes.DefaultSize, cfg.GetMaxReceiveSize())
}

func TestConfigRejectsNegativeUnaryTimeout(t *testing.T) {
	cfg := &http.Config{Config: server.Config{}, Timeout: -time.Second}

	require.Error(t, test.Validator.Struct(cfg))
}

func TestConfigRequiresRegistryForOpaqueRoutes(t *testing.T) {
	cfg := test.NewHTTPTransportConfig()
	cfg.Token = test.NewToken()
	require.NoError(t, test.Validator.Struct(cfg))

	cfg.Token.Opaque = test.NewOpaqueClientToken("env:REPORTS_TOKEN").Opaque
	require.Error(t, test.Validator.Struct(cfg))

	cfg.Token.Opaque.Tokens = opaque.Tokens{}
	require.NoError(t, test.Validator.Struct(cfg))
}

func TestConfigRequiresNonblankUniqueSessionUserNames(t *testing.T) {
	cfg := test.NewHTTPTransportConfig()
	cfg.Session = &session.Config{Users: user.Users{
		{Name: "alice", PasswordHash: test.FilePath("secrets/alice")},
		{Name: "bob", PasswordHash: test.FilePath("secrets/bob")},
	}}
	require.NoError(t, test.Validator.Struct(cfg))

	cfg.Session.Users[1].Name = "alice"
	require.ErrorContains(t, test.Validator.Struct(cfg), "unique")

	for _, name := range []string{"", " \t "} {
		cfg.Session.Users[1].Name = name
		require.ErrorContains(t, test.Validator.Struct(cfg), "notblank")
	}
}

func TestConfigValidatesSessionStore(t *testing.T) {
	memory := &driver.Config{Kind: "ttlcache"}
	redis := &driver.Config{Kind: "redis", Options: map[string]any{"url": "env:SESSION_REDIS_URL"}}

	for _, tt := range []struct {
		name           string
		store          *driver.Config
		idle, lifetime time.Duration
		invalid        string
	}{
		{"password only", nil, 0, 0, ""},
		{"memory", memory, time.Minute, time.Hour, ""},
		{"redis", redis, time.Minute, time.Hour, ""},
		{"missing kind", &driver.Config{}, time.Minute, time.Hour, "Kind"},
		{"missing idle timeout", memory, 0, time.Hour, "IdleTimeout"},
		{"negative idle timeout", memory, -time.Second, time.Hour, "IdleTimeout"},
		{"missing lifetime", memory, time.Minute, 0, "Lifetime"},
		{"negative lifetime", memory, time.Minute, -time.Second, "Lifetime"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := test.NewHTTPTransportConfig()
			cfg.Session = &session.Config{Users: user.Users{}, Store: tt.store, IdleTimeout: tt.idle, Lifetime: tt.lifetime}
			err := test.Validator.Struct(cfg)
			if tt.invalid == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.invalid)
			}
		})
	}
}

func TestSessionUsesShorterTimeoutForInitialTTL(t *testing.T) {
	cfg := test.NewSessionConfig(t, "ttlcache")
	require.Equal(t, 30*time.Minute, cfg.IdleTimeout)
	require.Equal(t, 8*time.Hour, cfg.Lifetime)
	require.Equal(t, 30*time.Minute, cfg.GetInitialTTL())

	cfg.Lifetime = 15 * time.Minute
	require.Equal(t, 15*time.Minute, cfg.GetInitialTTL())
}
