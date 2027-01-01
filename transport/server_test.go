package transport_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/cache"
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/flag"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/module"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/server"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/debug"
	transportgrpc "github.com/alexfalkowski/go-service/v4/transport/grpc"
	grpctoken "github.com/alexfalkowski/go-service/v4/transport/grpc/token"
	transporthttp "github.com/alexfalkowski/go-service/v4/transport/http"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	httptoken "github.com/alexfalkowski/go-service/v4/transport/http/token"
	"github.com/alexfalkowski/go-service/v4/transport/token/errors"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/stretchr/testify/require"
)

func TestNewServersReturnsConfiguredServicesInOrder(t *testing.T) {
	httpService := newService("http")
	grpcService := newService("grpc")
	debugService := newService("debug")

	tests := []struct {
		name   string
		params transport.ServersParams
		want   []*server.Service
	}{
		{name: "none", want: []*server.Service{}},
		{
			name: "http only",
			params: transport.ServersParams{
				HTTP: &transporthttp.Server{Service: httpService},
			},
			want: []*server.Service{httpService},
		},
		{
			name: "grpc only",
			params: transport.ServersParams{
				GRPC: &transportgrpc.Server{Service: grpcService},
			},
			want: []*server.Service{grpcService},
		},
		{
			name: "debug only",
			params: transport.ServersParams{
				Debug: &debug.Server{Service: debugService},
			},
			want: []*server.Service{debugService},
		},
		{
			name: "http and debug",
			params: transport.ServersParams{
				HTTP:  &transporthttp.Server{Service: httpService},
				Debug: &debug.Server{Service: debugService},
			},
			want: []*server.Service{httpService, debugService},
		},
		{
			name: "all",
			params: transport.ServersParams{
				HTTP:  &transporthttp.Server{Service: httpService},
				GRPC:  &transportgrpc.Server{Service: grpcService},
				Debug: &debug.Server{Service: debugService},
			},
			want: []*server.Service{httpService, grpcService, debugService},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, transport.NewServers(tt.params))
		})
	}
}

func TestServerRejectsInvalidListenerAddresses(t *testing.T) {
	for _, file := range []string{"invalid_http.config.yaml", "invalid_grpc.config.yaml", "invalid_debug.config.yaml"} {
		t.Run(file, func(t *testing.T) {
			_, err := signal.NewApp(module.Server, serverConfig(file))
			require.ErrorContains(t, err, "unknown port")
		})
	}
}

func TestServerChecksCredentialsBeforeBindingListeners(t *testing.T) {
	for _, fixture := range []struct{ key, file string }{
		{"HTTP_TOKENS", "secrets/http-tokens.csv"},
		{"GRPC_TOKENS", "secrets/grpc-tokens.csv"},
		{"SESSION_USERS", "secrets/users.htpasswd"},
	} {
		data, err := test.FS.ReadFile(test.Path(fixture.file))
		require.NoError(t, err)
		t.Setenv(fixture.key, bytes.String(data))
	}

	// With valid credentials, startup reaches the intentionally invalid listener ports.
	cfg := serverConfig("invalid_credentials.config.yaml")
	_, err := signal.NewApp(module.Server, cfg)
	require.ErrorContains(t, err, "unknown port")

	for _, key := range []string{"HTTP_TOKENS", "GRPC_TOKENS"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "id,subject,hash,expires_at\nreports,reporting,private-hash,invalid-expiry")
			_, err := signal.NewApp(module.Server, cfg)
			require.ErrorContains(t, err, "invalid expiry")
			require.NotContains(t, err.Error(), "private-hash")
		})
	}

	t.Run("missing account source", func(t *testing.T) {
		require.NoError(t, os.Unsetenv("SESSION_USERS"))
		_, err := signal.NewApp(module.Server, cfg)
		require.ErrorContains(t, err, "session.users: cannot read source")

		// A service can supply a different account source before the provider loads.
		_, err = signal.NewApp(module.Server, cfg, signal.Decorate(func(users *user.Config) *user.Config {
			users.Source = test.FilePath("secrets/users.htpasswd")
			return users
		}))
		require.ErrorContains(t, err, "unknown port")
	})
}

func TestServerUsesSeparateOpaqueRegistries(t *testing.T) {
	load := func(t *testing.T, opts ...signal.Option) (httptoken.Verifier, grpctoken.Verifier) {
		t.Helper()
		var (
			http httptoken.Verifier
			grpc grpctoken.Verifier
		)

		app, err := signal.NewApp(
			module.Server,
			serverConfig("opaque_sources.config.yaml"),
			signal.Module(opts...),
			signal.Register(func(h httptoken.VerifierMap, g grpctoken.VerifierMap) {
				http, grpc = h[auth.Opaque], g[auth.Opaque]
			}),
		)
		require.NoError(t, err)
		require.NoError(t, app.Run(t.Context()))
		require.NotNil(t, http)
		require.NotNil(t, grpc)
		return http, grpc
	}

	http, grpc := load(t)
	bearer := []byte(test.OpaqueToken("reports"))
	subject, err := http.Verify(bearer, "GET /reports")
	require.NoError(t, err)
	require.Equal(t, "reporting", subject)

	_, err = grpc.Verify(bearer, "/greet.v1.GreeterService/SayHello")
	require.ErrorIs(t, err, errors.ErrInvalidMatch)

	bearer = []byte(test.OpaqueToken("stream"))
	_, err = http.Verify(bearer, "GET /reports")
	require.ErrorIs(t, err, errors.ErrInvalidMatch)

	subject, err = grpc.Verify(bearer, "/greet.v1.GreeterService/SayHello")
	require.NoError(t, err)
	require.Equal(t, "reporting", subject)

	t.Run("empty HTTP registry leaves gRPC enabled", func(t *testing.T) {
		t.Setenv("HTTP_TOKENS", "")
		http, grpc := load(t, signal.Decorate(func(cfg *transporthttp.Config) *transporthttp.Config {
			cfg.Token.Opaque.Registry.Source = "env:HTTP_TOKENS"
			return cfg
		}))
		_, err := http.Verify([]byte(test.OpaqueToken("reports")), "GET /reports")
		require.ErrorIs(t, err, errors.ErrInvalidMatch)
		subject, err := grpc.Verify([]byte(test.OpaqueToken("stream")), "/greet.v1.GreeterService/SayHello")
		require.NoError(t, err)
		require.Equal(t, "reporting", subject)
	})
}

func TestServerVerifiesPasswordsWithoutSessionStore(t *testing.T) {
	var (
		verifier *user.Verifier
		manager  *session.Manager
	)
	app, err := signal.NewApp(
		module.Server,
		serverConfig("session.config.yaml"),
		signal.Decorate(func(cfg *session.Config) *session.Config {
			cfg.Store = nil
			return cfg
		}),
		signal.Register(func(v *user.Verifier, m *session.Manager) {
			verifier, manager = v, m
		}),
	)
	require.NoError(t, err)
	require.NoError(t, app.Run(t.Context()))
	require.Nil(t, manager)
	subject, err := verifier.Verify("alice", "password")
	require.NoError(t, err)
	require.Equal(t, "user:alice", subject)
}

func TestServerKeepsSessionsWhenApplicationCacheIsFlushed(t *testing.T) {
	var (
		c       *cache.Cache
		manager *session.Manager
	)
	app, err := signal.NewApp(
		module.Server,
		serverConfig("session.config.yaml"),
		signal.Register(func(application *cache.Cache, sessions *session.Manager) {
			c, manager = application, sessions
		}),
	)
	require.NoError(t, err)
	require.NoError(t, app.Run(t.Context()))
	require.NotNil(t, c)
	require.NotNil(t, manager)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/login", http.NoBody)
	res := httptest.NewRecorder()
	proof, err := manager.CSRF(res, req)
	require.NoError(t, err)
	cookie := test.RequireSessionCookie(t, res)

	require.NoError(t, c.Flush(t.Context()))
	req.AddCookie(cookie)
	current, err := manager.CSRF(httptest.NewRecorder(), req)
	require.NoError(t, err)
	require.Equal(t, proof, current)
}

func serverConfig(file string) signal.Option {
	return signal.Constructor(func() (*os.FS, env.Name, env.Version, *flag.FlagSet) {
		set := flag.NewFlagSet("test")
		set.AddConfig(test.FilePath("configs/" + file))
		return test.FS, test.Name, test.Version, set
	})
}

func newService(name string) *server.Service {
	return server.NewService(name, &test.NoopServer{}, nil, test.NewShutdowner())
}
