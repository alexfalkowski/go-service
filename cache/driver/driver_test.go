package driver_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/cache"
	"github.com/alexfalkowski/go-service/v4/cache/config"
	"github.com/alexfalkowski/go-service/v4/cache/driver"
	"github.com/alexfalkowski/go-service/v4/cache/driver/errors"
	"github.com/alexfalkowski/go-service/v4/cache/driver/internal/redis"
	"github.com/alexfalkowski/go-service/v4/cache/driver/internal/ttlcache"
	"github.com/stretchr/testify/require"
)

var (
	_ cache.Pinger = (*redis.Driver)(nil)
	_ cache.Pinger = (*ttlcache.Driver)(nil)
)

func TestNewDriverReturnsConfiguredDriverOrError(t *testing.T) {
	tests := []struct {
		config  *config.Config
		err     error
		name    string
		wantNil bool
	}{
		{name: "disabled", wantNil: true},
		{name: "ttlcache", config: &config.Config{Kind: "ttlcache"}},
		{name: "unknown", config: &config.Config{Kind: "unknown"}, err: errors.ErrNotFound, wantNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := driver.NewDriver(driver.DriverParams{Config: tt.config})
			require.ErrorIs(t, err, tt.err)
			if tt.wantNil {
				require.Nil(t, d)
				return
			}

			require.NotNil(t, d)
		})
	}
}
