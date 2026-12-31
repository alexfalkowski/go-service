package access_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/stretchr/testify/require"
)

func TestNewControllerLoadsConfiguredPolicy(t *testing.T) {
	controller, err := access.NewController(nil, test.FS)
	require.NoError(t, err)
	require.Nil(t, controller)

	for _, tt := range []struct {
		name   string
		policy string
		err    error
	}{
		{name: "missing policy file", policy: test.FilePath("configs/bob")},
		{name: "missing policy env source", policy: "env:ACCESS_POLICY", err: os.ErrEnvSourceMissing},
		{name: "empty policy"},
		{
			name:   "scoped role membership",
			policy: "p, role:reader, reports:read\ng, user:bob, role:reader\ng, user:alice, role:reader, http:GET /a/reports",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			controller, err := access.NewController(&access.Config{Policy: tt.policy}, test.FS)
			require.Error(t, err)
			require.Nil(t, controller)
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)
			}
		})
	}
}

func TestHasAccessChecksNamedPermissions(t *testing.T) {
	cfg := test.NewAccessConfig()
	policy, err := cfg.GetPolicy(test.FS)
	require.NoError(t, err)
	t.Setenv("ACCESS_POLICY", policy)

	for _, source := range []struct {
		name   string
		policy string
	}{
		{"file", cfg.Policy},
		{"environment", "env:ACCESS_POLICY"},
		{"literal", policy},
	} {
		t.Run(source.name, func(t *testing.T) {
			controller, err := access.NewController(&access.Config{Policy: source.policy}, test.FS)
			require.NoError(t, err)

			for _, tt := range []struct {
				name       string
				user       string
				permission string
				allowed    bool
			}{
				{"inherited role", "frontend", "greetings:send", true},
				{"direct grant", "admin-api", "greetings:list", true},
				{"different permission", "frontend", "greetings:list", false},
				{"different subject", "admin-api", "greetings:send", false},
				{"unknown subject", "guest", "greetings:send", false},
				{"unknown permission", "frontend", "greetings:delete", false},
			} {
				t.Run(tt.name, func(t *testing.T) {
					ctx := meta.WithAttributes(t.Context(), meta.WithUserID(meta.String(tt.user)))
					ok, err := controller.HasAccess(ctx, tt.permission)
					require.NoError(t, err)
					require.Equal(t, tt.allowed, ok)
				})
			}
		})
	}
}
