package access_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/stretchr/testify/require"
)

func TestNewControllerLoadsConfiguredModelsAndPolicies(t *testing.T) {
	_, err := access.NewController(&access.Config{
		Model:  test.FilePath("configs/rbac.conf"),
		Policy: test.FilePath("configs/bob"),
	}, test.FS)
	require.Error(t, err)

	controller, err := access.NewController(nil, test.FS)
	require.NoError(t, err)
	require.Nil(t, controller)
}

func TestHasAccessAllowsConfiguredPrincipalAndOperationOnly(t *testing.T) {
	config := test.NewAccessConfig()

	controller, err := access.NewController(config, test.FS)
	require.NoError(t, err)

	tests := []struct {
		name          string
		user          string
		transport     string
		serviceMethod string
		access        bool
	}{
		{name: "allowed say hello", user: "frontend", transport: "grpc", serviceMethod: "/greet.v1.GreeterService/SayHello", access: true},
		{name: "denied wrong method", user: "frontend", transport: "grpc", serviceMethod: "/greet.v1.GreeterService/ListGreetings"},
		{name: "denied wrong user", user: "admin-api", transport: "grpc", serviceMethod: "/greet.v1.GreeterService/SayHello"},
		{name: "denied unknown user", user: "guest", transport: "grpc", serviceMethod: "/greet.v1.GreeterService/SayHello"},
		{name: "denied unknown transport", user: "frontend", transport: "http", serviceMethod: "/greet.v1.GreeterService/SayHello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := meta.WithAttributes(t.Context(),
				meta.WithUserID(meta.String(tt.user)),
				meta.WithTransport(meta.String(tt.transport)),
				meta.WithServiceMethod(meta.String(tt.serviceMethod)),
			)

			ok, err := controller.HasAccess(ctx)
			require.NoError(t, err)
			require.Equal(t, tt.access, ok)
		})
	}
}

func TestHasAccessUsesTransportServiceMethod(t *testing.T) {
	controller, err := access.NewController(&access.Config{
		Model:  test.FilePath("configs/rbac.conf"),
		Policy: "p, frontend, http:GET /users/{id}, invoke",
	}, test.FS)
	require.NoError(t, err)

	ctx := meta.WithAttributes(t.Context(),
		meta.WithUserID(meta.String("frontend")),
		meta.WithTransport(meta.String("http")),
		meta.WithServiceMethod(meta.String("GET /users/{id}")),
	)

	ok, err := controller.HasAccess(ctx)
	require.NoError(t, err)
	require.True(t, ok)
}

func TestNewControllerRejectsInvalidModelOrPolicySources(t *testing.T) {
	tests := []struct {
		err    error
		config *access.Config
		name   string
	}{
		{
			name: "missing model env source",
			config: &access.Config{
				Model:  "env:ACCESS_MODEL",
				Policy: test.FilePath("configs/rbac.csv"),
			},
			err: os.ErrEnvSourceMissing,
		},
		{
			name: "missing policy env source",
			config: &access.Config{
				Model:  test.FilePath("configs/rbac.conf"),
				Policy: "env:ACCESS_POLICY",
			},
			err: os.ErrEnvSourceMissing,
		},
		{
			name: "invalid model content",
			config: &access.Config{
				Model:  "not a casbin model",
				Policy: test.FilePath("configs/rbac.csv"),
			},
		},
		{
			name: "empty policy content",
			config: &access.Config{
				Model: test.FilePath("configs/rbac.conf"),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			controller, err := access.NewController(tt.config, test.FS)
			require.Error(t, err)
			require.Nil(t, controller)

			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)
			}
		})
	}
}

func TestHasAccessWithEnvSources(t *testing.T) {
	model, err := test.FS.ReadFile(test.Path("configs/rbac.conf"))
	require.NoError(t, err)

	policy, err := test.FS.ReadFile(test.Path("configs/rbac.csv"))
	require.NoError(t, err)

	t.Setenv("ACCESS_MODEL", string(model))
	t.Setenv("ACCESS_POLICY", string(policy))

	controller, err := access.NewController(&access.Config{
		Model:  "env:ACCESS_MODEL",
		Policy: "env:ACCESS_POLICY",
	}, test.FS)
	require.NoError(t, err)

	ctx := meta.WithAttributes(t.Context(),
		meta.WithUserID(meta.String("frontend")),
		meta.WithTransport(meta.String("grpc")),
		meta.WithServiceMethod(meta.String("/greet.v1.GreeterService/SayHello")),
	)

	ok, err := controller.HasAccess(ctx)
	require.NoError(t, err)
	require.True(t, ok)
}

func TestHasAccessWithLiteralSources(t *testing.T) {
	model, err := test.FS.ReadFile(test.Path("configs/rbac.conf"))
	require.NoError(t, err)

	policy, err := test.FS.ReadFile(test.Path("configs/rbac.csv"))
	require.NoError(t, err)

	controller, err := access.NewController(&access.Config{
		Model:  string(model),
		Policy: string(policy),
	}, test.FS)
	require.NoError(t, err)

	ctx := meta.WithAttributes(t.Context(),
		meta.WithUserID(meta.String("frontend")),
		meta.WithTransport(meta.String("grpc")),
		meta.WithServiceMethod(meta.String("/greet.v1.GreeterService/SayHello")),
	)

	ok, err := controller.HasAccess(ctx)
	require.NoError(t, err)
	require.True(t, ok)
}
