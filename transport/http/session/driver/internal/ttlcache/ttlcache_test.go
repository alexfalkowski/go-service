package ttlcache_test

import (
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver/errors"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver/internal/ttlcache"
	"github.com/alexfalkowski/go-sync"
	"github.com/stretchr/testify/require"
)

func TestTTLCacheHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	d := ttlcache.NewDriver(1)
	require.ErrorIs(t, d.Save(ctx, "key", "value", 0), context.Canceled)
	require.ErrorIs(t, d.SavePreSession(ctx, "key", "value", 0), context.Canceled)
	_, err := d.Get(ctx, "key")
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, d.Delete(ctx, "key"), context.Canceled)
	require.ErrorIs(t, d.Consume(ctx, "key"), context.Canceled)
	require.ErrorIs(t, d.Refresh(ctx, "key", time.Now()), context.Canceled)
}

func TestTTLCacheOnlyRefreshExtendsExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := ttlcache.NewDriver(2)
		ctx := t.Context()
		deadline := time.Now().Add((4 * time.Second).Duration())

		require.NoError(t, d.Save(ctx, "read", "value", 3*time.Second))
		require.NoError(t, d.Save(ctx, "refreshed", "value", 3*time.Second))
		time.Sleep(2 * time.Second)

		value, err := d.Get(ctx, "read")
		require.NoError(t, err)
		require.Equal(t, "value", value)
		require.NoError(t, d.Refresh(ctx, "refreshed", deadline))
		// A delayed refresh must not shorten the newer deadline.
		require.NoError(t, d.Refresh(ctx, "refreshed", deadline.Add(-time.Second.Duration())))

		time.Sleep(1500 * time.Millisecond)
		_, err = d.Get(ctx, "read")
		require.ErrorIs(t, err, errors.ErrMissing)
		value, err = d.Get(ctx, "refreshed")
		require.NoError(t, err)
		require.Equal(t, "value", value)

		time.Sleep(time.Until(deadline) + time.Nanosecond)
		_, err = d.Get(ctx, "refreshed")
		require.ErrorIs(t, err, errors.ErrMissing)
	})
}

func TestTTLCacheRefreshCannotRestoreMissingEntries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := ttlcache.NewDriver(2)
		ctx := t.Context()
		require.NoError(t, d.Save(ctx, "expired", "value", time.Second))
		require.NoError(t, d.Save(ctx, "deleted", "value", time.Minute))
		require.NoError(t, d.Delete(ctx, "deleted"))
		require.NoError(t, d.Save(ctx, "consumed", "value", time.Minute))
		require.NoError(t, d.Consume(ctx, "consumed"))
		time.Sleep(2 * time.Second)

		for _, key := range []string{"expired", "deleted", "consumed"} {
			require.ErrorIs(t, d.Consume(ctx, key), errors.ErrMissing, key)
			err := d.Refresh(ctx, key, time.Now().Add(time.Minute.Duration()))
			require.ErrorIs(t, err, errors.ErrMissing, key)
			_, err = d.Get(ctx, key)
			require.ErrorIs(t, err, errors.ErrMissing, key)
		}
	})
}

func TestTTLCacheBoundsConcurrentPreSessions(t *testing.T) {
	d := ttlcache.NewDriver(2)
	ctx := t.Context()
	require.NoError(t, d.Save(ctx, "login", "value", time.Minute))

	const goroutines = 16
	var group sync.WaitGroup
	keys := make([]string, goroutines)
	errs := make([]error, goroutines)
	for i := range goroutines {
		keys[i] = fmt.Sprintf("proof-%d", i)
		group.Go(func() {
			errs[i] = d.SavePreSession(ctx, keys[i], "proof", time.Minute)
		})
	}
	group.Wait()

	var live int
	for i, key := range keys {
		require.NoError(t, errs[i])
		if _, err := d.Get(ctx, key); err == nil {
			live++
		} else {
			require.ErrorIs(t, err, errors.ErrMissing)
		}
	}
	require.Equal(t, 1, live)
	require.NoError(t, d.Save(ctx, "second", "value", time.Minute))
	require.ErrorIs(t, d.SavePreSession(ctx, "another", "proof", time.Minute), ttlcache.ErrFull)
	for _, key := range []string{"login", "second"} {
		value, err := d.Get(ctx, key)
		require.NoError(t, err)
		require.Equal(t, "value", value)
	}
}
