package redis_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver/errors"
	session "github.com/alexfalkowski/go-service/v4/transport/http/session/driver/internal/redis"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestRedisClosesOnStop(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	d, err := session.NewDriver(lc, test.FS, test.SessionRedisURL, nil)
	require.NoError(t, err)
	lc.RequireStart()
	lc.RequireStop()

	require.ErrorIs(t, d.Consume(t.Context(), "missing"), redis.ErrClosed)
}

func TestRedisRefreshHonorsRequestDeadline(t *testing.T) {
	// Leave the connection queued so Redis never replies to the client.
	listener, err := net.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, listener.Close())
	})

	d := test.NewRedisSessionDriver(t, "redis://"+listener.Addr().String()+"?max_retries=-1&read_timeout=2s")

	start := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err = d.Refresh(ctx, "key", start.Add(time.Minute.Duration()))
	var timeout interface{ Timeout() bool }
	require.ErrorAs(t, err, &timeout)
	require.True(t, timeout.Timeout())
	require.Less(t, time.Since(start), time.Second, "the request deadline must precede the Redis read timeout")
}

func TestRedisConsumesLiveEntryOnce(t *testing.T) {
	d := test.NewRedisSessionDriver(t, test.SessionRedisURL)

	ctx := t.Context()
	const key = "session-store-consume"
	require.NoError(t, d.SavePreSession(ctx, key, "value", time.Minute))
	require.NoError(t, d.Consume(ctx, key))
	require.ErrorIs(t, d.Consume(ctx, key), errors.ErrMissing)
	require.NoError(t, d.Delete(ctx, key), "ordinary deletion remains idempotent")
}

func TestRedisRefreshesOnlyLiveEntries(t *testing.T) {
	d := test.NewRedisSessionDriver(t, test.SessionRedisURL)

	opts, err := redis.ParseURL(test.SessionRedisURL)
	require.NoError(t, err)
	client := redis.NewClient(opts)
	t.Cleanup(func() {
		require.NoError(t, client.Close())
	})

	ctx := t.Context()
	key := "session-store-refresh"
	deadline := time.Now().Add((2 * time.Minute).Duration())

	require.NoError(t, d.Save(ctx, key, "value", time.Minute))
	t.Cleanup(func() {
		require.NoError(t, d.Delete(context.WithoutCancel(ctx), key))
	})
	expiryMillis := func() int64 {
		t.Helper()
		expiry, err := client.PExpireTime(ctx, key).Result()
		require.NoError(t, err)
		return int64(expiry / time.Millisecond.Duration())
	}

	before := expiryMillis()
	value, err := d.Get(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "value", value)
	require.Equal(t, before, expiryMillis(), "reads leave the deadline unchanged")

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	for _, step := range []struct {
		name  string
		ctx   context.Context
		until time.Time
		want  error
	}{
		{"extend", ctx, deadline, nil},
		{"delayed refresh", ctx, deadline.Add(-time.Second.Duration()), nil},
		{"canceled refresh", canceled, deadline.Add(time.Minute.Duration()), context.Canceled},
	} {
		require.ErrorIs(t, d.Refresh(step.ctx, key, step.until), step.want, step.name)
		require.Equal(t, deadline.UnixMilli(), expiryMillis(), step.name)
	}
	value, err = d.Get(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "value", value)

	require.NoError(t, client.PExpireAt(ctx, key, time.Now().Add(-time.Second.Duration())).Err())
	require.ErrorIs(t, d.Refresh(ctx, key, deadline), errors.ErrMissing)
	require.ErrorIs(t, d.Consume(ctx, key), errors.ErrMissing)
	_, err = d.Get(ctx, key)
	require.ErrorIs(t, err, errors.ErrMissing)

	require.NoError(t, d.Save(ctx, key, "value", time.Minute))
	require.NoError(t, d.Delete(ctx, key))
	require.ErrorIs(t, d.Refresh(ctx, key, deadline), errors.ErrMissing)
	_, err = d.Get(ctx, key)
	require.ErrorIs(t, err, errors.ErrMissing)
}
