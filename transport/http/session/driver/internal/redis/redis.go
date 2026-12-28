// Package redis provides the Redis session driver.
package redis

import (
	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/internal/telemetry"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/runtime"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v4/time"
	drivererrors "github.com/alexfalkowski/go-service/v4/transport/http/session/driver/errors"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
	notifications "github.com/redis/go-redis/v9/maintnotifications"
)

// NewDriver opens a dedicated Redis client for browser sessions.
func NewDriver(lc signal.Lifecycle, fs *os.FS, source string, log *logger.Logger) (*Driver, error) {
	data, err := fs.ReadSource(source)
	if err != nil {
		return nil, err
	}

	opts, err := redis.ParseURL(bytes.String(data))
	if err != nil {
		return nil, drivererrors.ErrInvalidURL
	}

	// Bound socket reads and writes by the caller's deadline.
	opts.ContextTimeoutEnabled = true
	opts.MaintNotificationsConfig = &notifications.Config{
		Mode: notifications.ModeDisabled,
	}
	if log != nil {
		redis.SetLogger(redisLogger{logger: log})
	}

	client := redis.NewClient(opts)
	client.AddHook(operationHook{})
	if tracer.IsEnabled() {
		runtime.Must(redisotel.InstrumentTracing(client,
			redisotel.WithDBStatement(false),
			redisotel.WithTracerProvider(telemetry.NewRequestTracerProvider(tracer.GetProvider())),
		))
	}

	var metricsClose chan struct{}
	if metrics.IsEnabled() {
		metricsClose = make(chan struct{})
		runtime.Must(redisotel.InstrumentMetrics(client,
			redisotel.WithCloseChan(metricsClose),
			redisotel.WithMeterProvider(telemetry.NewRequestMeterProvider(metrics.GetMeterProvider())),
		))
	}

	lc.Append(signal.Hook{
		OnStop: func(context.Context) error {
			if metricsClose != nil {
				close(metricsClose)
			}

			return client.Close()
		},
	})

	return &Driver{client: client}, nil
}

// Driver stores browser sessions in Redis.
type Driver struct {
	client *redis.Client
}

// Consume removes a live key once and returns [drivererrors.ErrMissing] if it is gone.
func (d *Driver) Consume(ctx context.Context, key string) error {
	count, err := d.client.Del(ctx, key).Result()
	if err != nil {
		return err
	}
	if count == 0 {
		return drivererrors.ErrMissing
	}
	return nil
}

// Delete removes the session and succeeds if it is already gone.
func (d *Driver) Delete(ctx context.Context, key string) error {
	return d.client.Del(ctx, key).Err()
}

// Get reads the session without renewing its idle deadline.
func (d *Driver) Get(ctx context.Context, key string) (string, error) {
	value, err := d.client.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", drivererrors.ErrMissing
	}

	return value, err
}

// Refresh extends a live entry to expiresAt using Redis 7 or newer.
func (d *Driver) Refresh(ctx context.Context, key string, expiresAt time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	// A delayed refresh from another pod must not shorten a newer deadline.
	// PExpireAt does not expose GT. Redis returns zero for both a missing key
	// and a live key that already has an equal or later deadline.
	updated, err := d.client.Do(ctx, "PEXPIREAT", key, expiresAt.UnixMilli(), "GT").Bool()
	if err != nil || updated {
		return err
	}

	count, err := d.client.Exists(ctx, key).Result()
	if err != nil {
		return err
	}
	if count == 0 {
		return drivererrors.ErrMissing
	}

	return nil
}

// Save stores a signed-in session for its initial lifetime.
func (d *Driver) Save(ctx context.Context, key, value string, lifetime time.Duration) error {
	return d.client.Set(ctx, key, value, lifetime.Duration()).Err()
}

// SavePreSession stores a pre-session under the Redis server's eviction policy.
func (d *Driver) SavePreSession(ctx context.Context, key, value string, lifetime time.Duration) error {
	return d.Save(ctx, key, value, lifetime)
}
