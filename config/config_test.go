package config_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/config"
	"github.com/alexfalkowski/go-service/v4/config/options"
	"github.com/alexfalkowski/go-service/v4/encoding/base64"
	"github.com/alexfalkowski/go-service/v4/flag"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/limiter"
	"github.com/alexfalkowski/go-service/v4/transport/token/opaque"
	"github.com/stretchr/testify/require"
)

func TestConfigLoadsValidFileSources(t *testing.T) {
	tests := []struct {
		name string
		file string
	}{
		{name: "loads HJSON configuration", file: test.FilePath("configs/config.hjson")},
		{name: "loads TOML configuration", file: test.FilePath("configs/config.toml")},
		{name: "loads YAML configuration", file: test.FilePath("configs/config.yaml")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := flag.NewFlagSet("test")
			set.AddConfig(tt.file)

			decoder := test.NewDecoder(set)

			cfg, err := config.NewConfig[config.Config](decoder, test.Validator)
			require.NoError(t, err)
			verifyConfig(t, cfg)
		})
	}
}

func TestConfigExpandsHomeDirectoryInFileSource(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	data, err := test.FS.ReadFile(test.Path("configs/config.yaml"))
	require.NoError(t, err)
	require.NoError(t, test.FS.WriteFile(test.FS.Join(home, "config.yaml"), data, 0o600))

	set := flag.NewFlagSet("test")
	set.AddConfig("file:~/config.yaml")

	decoder := test.NewDecoder(set)

	cfg, err := config.NewConfig[config.Config](decoder, test.Validator)
	require.NoError(t, err)
	verifyConfig(t, cfg)
}

func TestConfigRejectsInvalidFileSources(t *testing.T) {
	tests := []struct {
		name string
		file string
	}{
		{name: "rejects invalid configuration", file: test.FilePath("configs/invalid.yaml")},
		{name: "rejects HTTP opaque auth without a registry", file: test.FilePath("configs/invalid_opaque_http.config.yaml")},
		{name: "rejects gRPC opaque auth without a registry", file: test.FilePath("configs/invalid_opaque_grpc.config.yaml")},
		{name: "rejects duplicate opaque token IDs", file: test.FilePath("configs/invalid_opaque_duplicate_id.config.yaml")},
		{name: "rejects a null session user", file: test.FilePath("configs/invalid_session_user.config.yaml")},
		{name: "rejects invalid logger kind", file: test.FilePath("configs/invalid_logger_kind.yaml")},
		{name: "rejects invalid metrics kind", file: test.FilePath("configs/invalid_metrics_kind.yaml")},
		{name: "rejects invalid telemetry configuration", file: test.FilePath("configs/invalid_telemetry.config.yaml")},
		{name: "rejects invalid telemetry batch", file: test.FilePath("configs/invalid_telemetry_batch.yaml")},
		{name: "rejects invalid telemetry cadence", file: test.FilePath("configs/invalid_telemetry_cadence.yaml")},
		{name: "rejects invalid trace configuration", file: test.FilePath("configs/invalid_trace.yaml")},
		{name: "rejects invalid tracer kind", file: test.FilePath("configs/invalid_tracer_kind.yaml")},
		{name: "rejects missing configuration file", file: test.FilePath("configs/missing.yml")},
		{name: "rejects shell script", file: test.FilePath("configs/script.sh")},
		{name: "rejects Go source file", file: test.FilePath("config.go")},
		{name: "rejects empty configuration source", file: strings.Empty},
		{name: "rejects missing environment variable", file: "env:BOB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := flag.NewFlagSet("test")
			set.AddConfig(tt.file)

			decoder := test.NewDecoder(set)

			_, err := config.NewConfig[config.Config](decoder, test.Validator)
			require.Error(t, err)
		})
	}
}

func TestConfigAcceptsValidSettings(t *testing.T) {
	tests := []struct {
		name string
		file string
	}{
		{name: "accepts batch configuration", file: test.FilePath("configs/valid_telemetry_batch.yaml")},
		{name: "accepts ignored telemetry tuning", file: test.FilePath("configs/valid_ignored_telemetry_tuning.yaml")},
		{name: "accepts an empty session user list", file: test.FilePath("configs/valid_empty_session_users.yaml")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := flag.NewFlagSet("test")
			set.AddConfig(tt.file)

			decoder := test.NewDecoder(set)

			_, err := config.NewConfig[config.Config](decoder, test.Validator)
			require.NoError(t, err)
		})
	}
}

func TestConfigEnablesTransportsWithTimeoutOnly(t *testing.T) {
	set := flag.NewFlagSet("test")
	set.AddConfig(test.FilePath("configs/valid_transport_timeout_only.yaml"))

	decoder := test.NewDecoder(set)

	cfg, err := config.NewConfig[config.Config](decoder, test.Validator)
	require.NoError(t, err)

	require.Nil(t, cfg.Transport.Debug, "HTTP and gRPC settings alone leave debug disabled")
	require.Nil(t, cfg.Transport.Hooks, "HTTP and gRPC settings alone leave webhooks disabled")

	t.Run("http", func(t *testing.T) {
		httpConfig := cfg.Transport.HTTP

		require.True(t, httpConfig.IsEnabled())
		require.Nil(t, httpConfig.Session)
		require.Zero(t, httpConfig.Config)
		require.Equal(t, 5*time.Second, httpConfig.GetTimeout())
		require.Equal(t, bytes.DefaultSize, httpConfig.GetMaxReceiveSize())
		require.Equal(t, time.DefaultTimeout, httpConfig.GetReadTimeout(), "read timeout uses the default")
		require.Equal(t, time.DefaultTimeout, httpConfig.GetWriteTimeout(), "write timeout uses the default")
	})

	t.Run("grpc", func(t *testing.T) {
		grpcConfig := cfg.Transport.GRPC

		require.True(t, grpcConfig.IsEnabled())
		require.Zero(t, grpcConfig.Config)
		require.Equal(t, 10*time.Second, grpcConfig.GetTimeout())
		require.Equal(t, bytes.DefaultSize, grpcConfig.GetMaxReceiveSize())
	})
}

func TestConfigRejectsInvalidTimeout(t *testing.T) {
	set := flag.NewFlagSet("test")
	set.AddConfig(test.FilePath("configs/invalid_time.config.yaml"))

	decoder := test.NewDecoder(set)

	_, err := config.NewConfig[config.Config](decoder, test.Validator)
	require.Error(t, err)
}

func TestConfigLoadsValidEnvironmentSources(t *testing.T) {
	tests := []struct {
		name string
		kind string
		path string
	}{
		{name: "loads YAML configuration from environment", kind: "yaml", path: "configs/config.yaml"},
		{name: "loads HJSON configuration from environment", kind: "hjson", path: "configs/config.hjson"},
		{name: "loads TOML configuration from environment", kind: "toml", path: "configs/config.toml"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := test.FS.ReadFile(test.Path(tt.path))
			require.NoError(t, err)

			t.Setenv("CONFIG", tt.kind+":"+base64.Encode(d))

			set := flag.NewFlagSet("test")
			set.AddConfig("env:CONFIG")

			decoder := test.NewDecoder(set)

			cfg, err := config.NewConfig[config.Config](decoder, test.Validator)
			require.NoError(t, err)
			verifyConfig(t, cfg)
		})
	}
}

func TestConfigReportsMissingEnvironmentSource(t *testing.T) {
	set := flag.NewFlagSet("test")
	set.AddConfig("env:CONFIG")

	decoder := test.NewDecoder(set)

	_, err := config.NewConfig[config.Config](decoder, test.Validator)
	require.ErrorIs(t, err, config.ErrEnvMissing)
	require.ErrorContains(t, err, "env CONFIG")
}

func TestConfigRejectsUnknownEnvironmentSourceKind(t *testing.T) {
	d, err := test.FS.ReadFile(test.Path("configs/config.yaml"))
	require.NoError(t, err)

	t.Setenv("CONFIG", "what:"+base64.Encode(d))

	set := flag.NewFlagSet("test")
	set.AddConfig("env:CONFIG")

	decoder := test.NewDecoder(set)

	_, err = config.NewConfig[config.Config](decoder, test.Validator)
	require.ErrorIs(t, err, config.ErrNoEncoder)
	require.ErrorContains(t, err, "env CONFIG")
	require.ErrorContains(t, err, "kind what")
}

func TestConfigRejectsUnknownFileSourceKind(t *testing.T) {
	set := flag.NewFlagSet("test")
	set.AddConfig("file:config.go")

	decoder := test.NewDecoder(set)

	_, err := config.NewConfig[config.Config](decoder, test.Validator)
	require.ErrorIs(t, err, config.ErrNoEncoder)
	require.ErrorContains(t, err, "file config.go")
	require.ErrorContains(t, err, "extension go")
}

func TestConfigRejectsInvalidEnvironmentSourceData(t *testing.T) {
	t.Setenv("CONFIG", "yaml:not_good")

	set := flag.NewFlagSet("test")
	set.AddConfig("env:CONFIG")

	decoder := test.NewDecoder(set)

	_, err := config.NewConfig[config.Config](decoder, test.Validator)
	require.Error(t, err)
}

func TestConfigLoadsValidDefaultLocationSources(t *testing.T) {
	tests := []struct {
		name string
		path string
		ext  string
	}{
		{name: "loads YAML configuration from default location", path: "configs/config.yaml", ext: ".yaml"},
		{name: "loads HJSON configuration from default location", path: "configs/config.hjson", ext: ".hjson"},
		{name: "loads TOML configuration from default location", path: "configs/config.toml", ext: ".toml"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", test.FS.Join(home, ".config"))

			configDir := os.UserConfigDir()
			path := test.FS.Join(configDir, test.Name.String())

			require.NoError(t, test.FS.MkdirAll(path, 0o777))

			data, err := test.FS.ReadFile(test.Path(tt.path))
			require.NoError(t, err)

			require.NoError(t, test.FS.WriteFile(test.FS.Join(path, test.Name.String()+tt.ext), data, 0o600))

			set := flag.NewFlagSet("test")
			set.AddConfig(strings.Empty)

			decoder := test.NewDecoder(set)

			cfg, err := config.NewConfig[config.Config](decoder, test.Validator)
			require.NoError(t, err)
			verifyConfig(t, cfg)

			require.NoError(t, test.FS.RemoveAll(path))
		})
	}
}

func TestConfigReportsMissingDefaultLocationSource(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", test.FS.Join(home, ".config"))

	set := flag.NewFlagSet("test")
	set.AddConfig(strings.Empty)

	decoder := test.NewDecoder(set)

	_, err := config.NewConfig[config.Config](decoder, test.Validator)
	require.ErrorIs(t, err, config.ErrLocationMissing)
	require.ErrorContains(t, err, "default config "+test.Name.String())
	require.ErrorContains(t, err, "/etc/"+test.Name.String()+"/"+test.Name.String()+".yaml")
}

func TestConfigRejectsUnknownDefaultLocationSourceKind(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", test.FS.Join(home, ".config"))

	configDir := os.UserConfigDir()
	path := test.FS.Join(configDir, test.Name.String())

	require.NoError(t, test.FS.MkdirAll(path, 0o777))

	data, err := test.FS.ReadFile(test.Path("configs/config.yaml"))
	require.NoError(t, err)

	require.NoError(t, test.FS.WriteFile(test.FS.Join(path, test.Name.String()+".yaml"), data, 0o600))

	set := flag.NewFlagSet("test")
	set.AddConfig("test:test")

	decoder := test.NewDecoder(set)

	_, err = config.NewConfig[config.Config](decoder, test.Validator)
	require.ErrorIs(t, err, config.ErrInvalidSource)
	require.ErrorContains(t, err, "source test:test")
}

func TestNewConfigRejectsEmptyDecodedConfig(t *testing.T) {
	_, err := config.NewConfig[config.Config](decoderFunc(func(any) error {
		return nil
	}), test.Validator)

	require.ErrorIs(t, err, config.ErrInvalidConfig)
}

func TestNewConfigSupportsNonComparableConfig(t *testing.T) {
	cfg, err := config.NewConfig[mapConfig](decoderFunc(func(v any) error {
		conf := v.(*mapConfig)
		conf.Values = map[string]string{"tenant": "test"}

		return nil
	}), test.Validator)

	require.NoError(t, err)
	require.Equal(t, map[string]string{"tenant": "test"}, cfg.Values)
}

func verifyConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	verifyCacheConfig(t, cfg)
	verifyCryptoConfig(t, cfg)
	verifyFeatureConfig(t, cfg)
	verifyIDConfig(t, cfg)
	verifySQLConfig(t, cfg)
	verifyTelemetryConfig(t, cfg)
	verifyTimeConfig(t, cfg)
	verifyDebugConfig(t, cfg)
	verifyGRPCConfig(t, cfg)
	verifyHooksConfig(t, cfg)
	verifyHTTPConfig(t, cfg)
}

func verifyCacheConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.Equal(t, "redis", cfg.Cache.Kind)
	require.Equal(t, "snappy", cfg.Cache.Compressor)
	require.Equal(t, "protobuf", cfg.Cache.Encoder)
	require.Equal(t, 4*bytes.MB, cfg.Cache.MaxSize)
	require.Equal(t, "file:../test/secrets/redis", cfg.Cache.Options["url"])
}

func verifyCryptoConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.True(t, cfg.Crypto.IsEnabled())
	require.True(t, cfg.Crypto.AES.IsEnabled())
	require.NotEmpty(t, cfg.Crypto.AES.Key)
	require.True(t, cfg.Crypto.Ed25519.IsEnabled())
	require.NotEmpty(t, cfg.Crypto.Ed25519.Public)
	require.NotEmpty(t, cfg.Crypto.Ed25519.Private)
	require.True(t, cfg.Crypto.HMAC.IsEnabled())
	require.NotEmpty(t, cfg.Crypto.HMAC.Key)
	require.True(t, cfg.Crypto.RSA.IsEnabled())
	require.NotEmpty(t, cfg.Crypto.RSA.Public)
	require.NotEmpty(t, cfg.Crypto.RSA.Private)
}

func verifyFeatureConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.Equal(t, "development", cfg.Environment.String())
	require.True(t, cfg.Feature.IsEnabled())
	require.Equal(t, "localhost:9000", cfg.Feature.Endpoint)
	require.Equal(t, "env:FEATURE_TOKEN", cfg.Feature.Token.Opaque.Bearer)
	require.Equal(t, 10*time.Second, cfg.Feature.Timeout)
	require.Equal(t, uint32(2), cfg.Feature.Breaker.MaxRequests)
	require.Equal(t, 15*time.Second, cfg.Feature.Breaker.Interval)
	require.Equal(t, 5*time.Second, cfg.Feature.Breaker.Timeout)
	require.Equal(t, uint32(4), cfg.Feature.Breaker.ConsecutiveFailures)
	require.InDelta(t, 0.5, cfg.Feature.Breaker.FailureRatio, 0)
	require.Equal(t, uint32(10), cfg.Feature.Breaker.MinRequests)
	require.Equal(t, 100*time.Millisecond, cfg.Feature.Retry.Backoff)
	require.Equal(t, time.Second, cfg.Feature.Retry.Timeout)
	require.Equal(t, uint64(3), cfg.Feature.Retry.Attempts)
	require.Equal(t, 5*time.Second, cfg.Feature.Retry.MaxBackoff)
}

func verifyIDConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.Equal(t, "uuid", cfg.ID.Kind)
}

func verifySQLConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.Len(t, cfg.SQL.PG.Reader.DSNs, 1)
	require.Equal(t, "file:../test/secrets/pg", cfg.SQL.PG.Reader.DSNs[0].Source)
	require.Equal(t, 4, cfg.SQL.PG.Reader.Settings.MaxIdleConns)
	require.Equal(t, 8, cfg.SQL.PG.Reader.Settings.MaxOpenConns)
	require.Equal(t, 20*time.Minute, cfg.SQL.PG.Reader.Settings.ConnMaxIdleTime)
	require.Equal(t, time.Hour, cfg.SQL.PG.Reader.Settings.ConnMaxLifetime)
	require.Len(t, cfg.SQL.PG.Writer.DSNs, 1)
	require.Equal(t, "file:../test/secrets/pg", cfg.SQL.PG.Writer.DSNs[0].Source)
	require.Equal(t, 2, cfg.SQL.PG.Writer.Settings.MaxIdleConns)
	require.Equal(t, 3, cfg.SQL.PG.Writer.Settings.MaxOpenConns)
	require.Equal(t, 10*time.Minute, cfg.SQL.PG.Writer.Settings.ConnMaxIdleTime)
	require.Equal(t, 30*time.Minute, cfg.SQL.PG.Writer.Settings.ConnMaxLifetime)
}

func verifyTelemetryConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.Equal(t, 4*bytes.KB, cfg.Telemetry.Metadata.MaxValueSize)
	require.Equal(t, "text", cfg.Telemetry.Logger.Kind)
	require.Equal(t, "info", cfg.Telemetry.Logger.Level)
	require.Equal(t, "payments", cfg.Telemetry.Attributes["k8s.namespace.name"])
	require.Equal(t, "instance-1", cfg.Telemetry.Attributes["service.instance.id"])
	require.Equal(t, "prometheus", cfg.Telemetry.Metrics.Kind)
	require.Equal(t, 30*time.Second, cfg.Telemetry.Metrics.Interval)
	require.Equal(t, 5*time.Second, cfg.Telemetry.Metrics.Timeout)
	require.Equal(t, "http.server.request.duration", cfg.Telemetry.Metrics.Views[0].Pattern)
	require.Equal(t, []float64{0.005, 0.01, 0.05, 0.1, 0.5, 1, 5}, cfg.Telemetry.Metrics.Views[0].Boundaries)
	require.Equal(t, "rpc.*.duration", cfg.Telemetry.Metrics.Views[1].Pattern)
	require.Equal(t, []float64{0.01, 0.1, 1}, cfg.Telemetry.Metrics.Views[1].Boundaries)
	require.Equal(t, []string{"tracecontext", "baggage", "b3"}, cfg.Telemetry.Propagation.Formats)
	require.Equal(t, "http://localhost:4318/v1/traces", cfg.Telemetry.Tracer.Endpoint)
	require.Equal(t, "otlp", cfg.Telemetry.Tracer.Kind)
	require.Equal(t, "http", cfg.Telemetry.Tracer.Protocol)
	require.Equal(t, "file:../test/certs/rootCA.pem", cfg.Telemetry.Tracer.TLS.CA)
	require.Equal(t, "file:../test/certs/client-cert.pem", cfg.Telemetry.Tracer.TLS.Cert)
	require.Equal(t, "file:../test/certs/client-key.pem", cfg.Telemetry.Tracer.TLS.Key)
	require.Equal(t, "collector.example.com", cfg.Telemetry.Tracer.TLS.ServerName)
	require.Equal(t, "ratio", cfg.Telemetry.Tracer.Sampler.Kind)
	require.InDelta(t, 0.25, cfg.Telemetry.Tracer.Sampler.Ratio, 0.001)
}

func verifyTimeConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.Equal(t, "nts", cfg.Time.Kind)
	require.Equal(t, "time.cloudflare.com", cfg.Time.Endpoint)
}

func verifyDebugConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.True(t, cfg.Transport.Debug.IsEnabled())
	require.Equal(t, "tcp://localhost:6060", cfg.Transport.Debug.Address)
	require.False(t, cfg.Transport.Debug.TLS.IsEnabled())
}

func verifyGRPCConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.Equal(t, "file:../test/configs/rbac.conf", cfg.Transport.Access.Model)
	require.Equal(t, "file:../test/configs/rbac.csv", cfg.Transport.Access.Policy)
	require.True(t, cfg.Transport.GRPC.Token.IsEnabled())
	require.Equal(t, time.Hour, cfg.Transport.GRPC.Token.JWT.Expiration)
	require.Equal(t, "iss", cfg.Transport.GRPC.Token.JWT.Issuer)
	require.Equal(t, "1234567890", cfg.Transport.GRPC.Token.JWT.Key)
	require.Equal(t, "file:../test/secrets/ed25519_public", cfg.Transport.GRPC.Token.JWT.Keys.Get("1234567890").Public)
	require.Equal(t, "file:../test/secrets/ed25519_private", cfg.Transport.GRPC.Token.JWT.Keys.Get("1234567890").Private)
	require.True(t, cfg.Transport.GRPC.Config.IsEnabled())
	require.Equal(t, "tcp://localhost:12000", cfg.Transport.GRPC.Address)
	require.Equal(t, 10*time.Second, cfg.Transport.GRPC.Timeout)
	require.Equal(t, 3*bytes.MB, cfg.Transport.GRPC.MaxReceiveSize)
	require.Equal(t, "user-agent", cfg.Transport.GRPC.Limiter.Kind)
	require.Equal(t, uint64(10), cfg.Transport.GRPC.Limiter.Tokens)
	require.Equal(t, time.Second, cfg.Transport.GRPC.Limiter.Interval)
	require.Equal(t, limiter.PathConfig{
		Kind:     "user-id",
		Interval: new(time.Minute),
		MaxKeys:  new(uint64(128)),
	}, cfg.Transport.GRPC.Limiter.Paths["/users.v1.Users/Create"])
	require.Equal(t,
		options.Map{
			"keepalive_enforcement_policy_ping_min_time": "10s",
			"keepalive_max_connection_idle":              "10s",
			"keepalive_max_connection_age":               "10s",
			"keepalive_max_connection_age_grace":         "10s",
			"keepalive_ping_time":                        "10s",
			"keepalive_ping_timeout":                     "10s",
			"max_concurrent_streams":                     "64",
			"connection_timeout":                         "3s",
			"max_header_list_size":                       "16MB",
			"initial_window_size":                        "1MB",
			"initial_conn_window_size":                   "2MB",
			"max_send_msg_size":                          "8MB",
		},
		cfg.Transport.GRPC.Options,
	)
	require.False(t, cfg.Transport.GRPC.TLS.IsEnabled())
}

func verifyHooksConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.Equal(t, "current", cfg.Transport.Hooks.Key)
	current := cfg.Transport.Hooks.Secrets.Get("current")
	require.Equal(t, "file:../test/secrets/hooks", current)
	previous := cfg.Transport.Hooks.Secrets.Get("previous")
	require.Equal(t, "file:../test/secrets/hooks_previous", previous)
}

func verifyHTTPConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	require.True(t, cfg.Transport.HTTP.Session.IsEnabled())
	require.Equal(t, "file:../test/secrets/alice-password-hash", cfg.Transport.HTTP.Session.Users.Get("alice"))
	require.True(t, cfg.Transport.HTTP.Token.IsEnabled())
	require.Equal(t, time.Hour, cfg.Transport.HTTP.Token.JWT.Expiration)
	require.Equal(t, "iss", cfg.Transport.HTTP.Token.JWT.Issuer)
	require.Equal(t, "1234567890", cfg.Transport.HTTP.Token.JWT.Key)
	require.Equal(t, "file:../test/secrets/ed25519_public", cfg.Transport.HTTP.Token.JWT.Keys.Get("1234567890").Public)
	require.Equal(t, "file:../test/secrets/ed25519_private", cfg.Transport.HTTP.Token.JWT.Keys.Get("1234567890").Private)
	require.NotNil(t, cfg.Transport.HTTP.Token.Opaque)
	require.Equal(t, opaque.Tokens{{
		ID:        "reports",
		Subject:   "service:reporting",
		Hash:      strings.Repeat("d", 64),
		ExpiresAt: new(time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC)),
	}}, cfg.Transport.HTTP.Token.Opaque.Tokens)
	require.True(t, cfg.Transport.HTTP.Config.IsEnabled())
	require.Equal(t, "tcp://localhost:11000", cfg.Transport.HTTP.Address)
	require.Equal(t, 10*time.Second, cfg.Transport.HTTP.Timeout)
	require.Equal(t, 2*bytes.MB, cfg.Transport.HTTP.MaxReceiveSize)
	require.Equal(t, "user-agent", cfg.Transport.HTTP.Limiter.Kind)
	require.Equal(t, uint64(10), cfg.Transport.HTTP.Limiter.Tokens)
	require.Equal(t, time.Second, cfg.Transport.HTTP.Limiter.Interval)
	require.Equal(t, limiter.PathConfig{Tokens: new(uint64(0))}, cfg.Transport.HTTP.Limiter.Paths["GET /users/{id}"])
	require.Equal(t,
		options.Map{
			"read_timeout":        "10s",
			"write_timeout":       "10s",
			"idle_timeout":        "10s",
			"read_header_timeout": "10s",
			"max_header_bytes":    "32KB",
		},
		cfg.Transport.HTTP.Options,
	)
	require.False(t, cfg.Transport.HTTP.TLS.IsEnabled())
}

type decoderFunc func(any) error

func (f decoderFunc) Decode(v any) error {
	return f(v)
}

type mapConfig struct {
	Values map[string]string `yaml:"values,omitempty" json:"values,omitempty" toml:"values,omitempty"`
}
