package driver_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver/errors"
	"github.com/stretchr/testify/require"
)

func TestRedisRejectsInvalidURL(t *testing.T) {
	for _, url := range []any{nil, 42, "", "redis://user:" + "secret%zz@localhost:6379"} {
		d, err := driver.NewDriver(driver.DriverParams{
			Lifecycle: test.NoopLifecycle{}, FS: test.FS,
			Config: &driver.Config{Kind: "redis", Options: map[string]any{"url": url}},
		})
		require.ErrorIs(t, err, errors.ErrInvalidURL)
		require.NotContains(t, err.Error(), "secret")
		require.Nil(t, d)
	}
}
