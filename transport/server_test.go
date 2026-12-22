package transport_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/debug"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/flag"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/module"
	"github.com/alexfalkowski/go-service/v3/net/server"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/token/errors"
	"github.com/alexfalkowski/go-service/v3/transport"
	transportgrpc "github.com/alexfalkowski/go-service/v3/transport/grpc"
	grpctoken "github.com/alexfalkowski/go-service/v3/transport/grpc/token"
	transporthttp "github.com/alexfalkowski/go-service/v3/transport/http"
	httptoken "github.com/alexfalkowski/go-service/v3/transport/http/token"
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

func TestServerUsesSeparateOpaqueRegistries(t *testing.T) {
	var (
		http          httptoken.Verifier
		grpc          grpctoken.Verifier
		httpGenerator httptoken.Generator
		grpcGenerator grpctoken.Generator
	)

	app, err := signal.NewApp(
		module.Server,
		signal.Constructor(func() (*os.FS, env.Name, env.Version, *flag.FlagSet) {
			set := flag.NewFlagSet("test")
			set.AddConfig(test.FilePath("configs/opaque_sources.config.yaml"))
			return test.FS, test.Name, test.Version, set
		}),
		signal.Register(func(h httptoken.Verifier, g grpctoken.Verifier) {
			http, grpc = h, g
		}),
		signal.Register(func(h httptoken.Generator, g grpctoken.Generator) {
			httpGenerator, grpcGenerator = h, g
		}),
	)
	require.NoError(t, err)
	require.NoError(t, app.Run(t.Context()))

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

	require.NotNil(t, httpGenerator)
	issued, err := httpGenerator.Generate("GET /reports", subject)
	require.ErrorIs(t, err, errors.ErrInvalidConfig)
	require.Empty(t, issued)

	require.NotNil(t, grpcGenerator)
	issued, err = grpcGenerator.Generate("/greet.v1.GreeterService/SayHello", subject)
	require.ErrorIs(t, err, errors.ErrInvalidConfig)
	require.Empty(t, issued)
}

func newService(name string) *server.Service {
	return server.NewService(name, &test.NoopServer{}, nil, test.NewShutdowner())
}
