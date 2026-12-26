package transport_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/flag"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/module"
	"github.com/alexfalkowski/go-service/v4/net/server"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/debug"
	transportgrpc "github.com/alexfalkowski/go-service/v4/transport/grpc"
	grpctoken "github.com/alexfalkowski/go-service/v4/transport/grpc/token"
	transporthttp "github.com/alexfalkowski/go-service/v4/transport/http"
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
	tokenHash, err := test.FS.ReadFile(test.Path("secrets/reports-token-hash"))
	require.NoError(t, err)
	passwordHash, err := test.FS.ReadFile(test.Path("secrets/alice-password-hash"))
	require.NoError(t, err)
	t.Setenv("REPORTS_TOKEN_HASH", string(tokenHash))
	t.Setenv("ALICE_PASSWORD_HASH", string(passwordHash))

	// With valid credentials, startup reaches the intentionally invalid listener ports.
	cfg := serverConfig("invalid_credentials.config.yaml")
	_, err = signal.NewApp(module.Server, cfg)
	require.ErrorContains(t, err, "unknown port")

	for _, tt := range []struct{ name, source, want string }{
		{name: "opaque token", source: "REPORTS_TOKEN_HASH", want: "invalid opaque token hash"},
		{name: "password", source: "ALICE_PASSWORD_HASH", want: "session.users[0].password_hash"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(tt.source, "invalid-private-hash")

			_, err := signal.NewApp(module.Server, cfg)
			require.ErrorContains(t, err, tt.want)
			require.NotContains(t, err.Error(), "invalid-private-hash")
		})
	}
}

func TestServerUsesSeparateOpaqueRegistries(t *testing.T) {
	var (
		http httptoken.Verifier
		grpc grpctoken.Verifier
	)

	app, err := signal.NewApp(
		module.Server,
		serverConfig("opaque_sources.config.yaml"),
		signal.Register(func(h httptoken.VerifierMap, g grpctoken.VerifierMap) {
			http, grpc = h[auth.Opaque], g[auth.Opaque]
		}),
	)
	require.NoError(t, err)
	require.NoError(t, app.Run(t.Context()))

	require.NotNil(t, http)
	require.NotNil(t, grpc)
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
