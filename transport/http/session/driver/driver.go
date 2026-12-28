package driver

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver/errors"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver/internal/redis"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver/internal/ttlcache"
	"github.com/alexfalkowski/go-signal/v2"
)

// DriverParams defines the dependencies for the session store [Driver].
type DriverParams struct {
	signal.In

	// Lifecycle registers backend shutdown hooks.
	Lifecycle signal.Lifecycle

	// FS resolves the Redis URL source.
	FS *os.FS

	// Config selects and configures the session store backend.
	Config *Config

	// Logger receives Redis logs when configured.
	Logger *logger.Logger
}

// NewDriver creates a dedicated session store. An omitted store disables browser sessions.
func NewDriver(params DriverParams) (Driver, error) {
	cfg := params.Config
	if !cfg.IsEnabled() {
		return nil, nil
	}

	switch cfg.Kind {
	case "ttlcache":
		return ttlcache.NewDriver(cfg.GetMaxEntries()), nil
	case "redis":
		url, _ := cfg.Options["url"].(string)
		if strings.IsEmpty(url) {
			return nil, errors.ErrInvalidURL
		}
		d, err := redis.NewDriver(params.Lifecycle, params.FS, url, params.Logger)
		if err != nil {
			return nil, err
		}
		return d, nil
	default:
		return nil, errors.ErrNotFound
	}
}

// Driver stores sessions and renews their idle deadlines independently of the application cache.
// Implementations must honor the provided context for blocking operations.
type Driver interface {
	// Consume atomically deletes a live session or returns [errors.ErrMissing].
	Consume(ctx context.Context, key string) error

	// Delete removes the session and succeeds if it is already gone.
	Delete(ctx context.Context, key string) error

	// Get reads a session without renewing it. Missing or expired sessions return [errors.ErrMissing].
	Get(ctx context.Context, key string) (string, error)

	// Refresh extends a live session to expiresAt without changing its value
	// or shortening a newer renewal. Missing or expired sessions return [errors.ErrMissing].
	Refresh(ctx context.Context, key string, expiresAt time.Time) error

	// Save stores a signed-in session for its initial lifetime.
	Save(ctx context.Context, key, value string, lifetime time.Duration) error

	// SavePreSession stores a session without displacing a signed-in session
	// from the bounded in-memory store.
	SavePreSession(ctx context.Context, key, value string, lifetime time.Duration) error
}
