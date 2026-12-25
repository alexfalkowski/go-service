package transport_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/transport"
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/stretchr/testify/require"
)

func TestNewAccessControllerBuildsConfiguredController(t *testing.T) {
	for _, tc := range []struct {
		name           string
		config         *access.Config
		wantController bool
	}{
		{name: "without access config"},
		{name: "with access config", config: test.NewAccessConfig(), wantController: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			controller, err := transport.NewAccessController(tc.config, test.FS)
			require.NoError(t, err)
			require.Equal(t, tc.wantController, controller != nil)
		})
	}
}
