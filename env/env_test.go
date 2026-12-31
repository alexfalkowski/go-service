package env_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/stretchr/testify/require"
)

func TestNewNameUsesEnvironmentOverrideOrDefault(t *testing.T) {
	require.Equal(t, "env.test", env.NewName(test.FS).String())

	t.Setenv("SERVICE_NAME", test.Name.String())
	require.Equal(t, "test", env.NewName(test.FS).String())
}

func TestNewUserAgentCombinesNameAndVersion(t *testing.T) {
	require.Equal(t, "test/1.0.0", env.NewUserAgent(env.Name("test"), env.Version("v1.0.0")).String())
	require.Equal(t, "test/test", env.NewUserAgent(env.Name("test"), env.Version("test")).String())
}

func TestNewUserIDUsesEnvironmentOverrideOrServiceName(t *testing.T) {
	t.Setenv("SERVICE_USER_ID", "")
	require.Equal(t, "service:test", env.NewUserID(test.Name).String())

	t.Setenv("SERVICE_USER_ID", "reports")
	require.Equal(t, "reports", env.NewUserID(test.Name).String())
}

func TestNewIDUsesEnvironmentOverrideOrGenerator(t *testing.T) {
	t.Run("generated default", func(t *testing.T) {
		generator := uuid.NewGenerator()

		require.NotEmpty(t, env.NewID(generator).String())
	})

	t.Run("env override", func(t *testing.T) {
		generator := uuid.NewGenerator()
		t.Setenv("SERVICE_ID", "new_id")

		require.Equal(t, "new_id", env.NewID(generator).String())
	})

	t.Run("env override without generator", func(t *testing.T) {
		t.Setenv("SERVICE_ID", "new_id")

		require.Equal(t, "new_id", env.NewID(nil).String())
	})
}
