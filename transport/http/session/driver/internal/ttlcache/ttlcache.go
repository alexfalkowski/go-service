// Package ttlcache provides the in-memory session driver.
package ttlcache

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	drivererrors "github.com/alexfalkowski/go-service/v4/transport/http/session/driver/errors"
	"github.com/alexfalkowski/go-sync"
	"github.com/jellydator/ttlcache/v3"
)

// ErrFull means all in-memory slots hold authenticated sessions.
var ErrFull = errors.New("session: store full")

// NewDriver creates a session store with a positive capacity shared by both kinds of session.
func NewDriver(maxEntries int) *Driver {
	return &Driver{
		sessions: ttlcache.New(
			ttlcache.WithCapacity[string, string](uint64(maxEntries)), //nolint:gosec // Config.GetMaxEntries returns a positive int.
			ttlcache.WithDisableTouchOnHit[string, string](),
		),
		preSessions: ttlcache.New(ttlcache.WithDisableTouchOnHit[string, string]()),
		maxEntries:  maxEntries,
	}
}

// Driver stores pre-sessions and signed-in sessions in separate eviction pools.
type Driver struct {
	sessions    *ttlcache.Cache[string, string]
	preSessions *ttlcache.Cache[string, string]
	maxEntries  int
	mu          sync.Mutex
}

// Delete removes a session if it exists.
func (d *Driver) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	d.pool(key).Delete(key)
	return nil
}

// Consume removes a live key once and returns [drivererrors.ErrMissing] if it is gone.
func (d *Driver) Consume(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.pool(key).GetAndDelete(key); !ok {
		return drivererrors.ErrMissing
	}
	return nil
}

// Get reads a session without renewing it.
func (d *Driver) Get(ctx context.Context, key string) (string, error) {
	if err := ctx.Err(); err != nil {
		return strings.Empty, err
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	item := d.pool(key).Get(key)
	if item == nil {
		return strings.Empty, drivererrors.ErrMissing
	}

	return item.Value(), nil
}

// Refresh extends a live session to expiresAt without shortening a newer renewal.
func (d *Driver) Refresh(ctx context.Context, key string, expiresAt time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	cache := d.pool(key)
	item := cache.Get(key)
	if item == nil {
		return drivererrors.ErrMissing
	}

	current := item.ExpiresAt()
	if current.IsZero() {
		return nil
	}

	now := time.Now()
	if !now.Before(current) {
		return drivererrors.ErrMissing
	}
	if expiresAt.After(current) {
		cache.Set(key, item.Value(), expiresAt.Sub(now))
	}
	return nil
}

// Save stores an authenticated session for its initial lifetime.
func (d *Driver) Save(ctx context.Context, key, value string, lifetime time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	d.sessions.DeleteExpired()
	if !d.sessions.Has(key) {
		d.preSessions.Delete(key)
		d.makeRoom()
	}
	d.sessions.Set(key, value, lifetime.Duration())
	return nil
}

// SavePreSession stores a pre-session without displacing a signed-in session.
func (d *Driver) SavePreSession(ctx context.Context, key, value string, lifetime time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	d.sessions.DeleteExpired()
	if d.sessions.Len() >= d.maxEntries || d.sessions.Has(key) {
		return ErrFull
	}
	if !d.preSessions.Has(key) {
		d.makeRoom()
	}
	d.preSessions.Set(key, value, lifetime.Duration())
	return nil
}

func (d *Driver) pool(key string) *ttlcache.Cache[string, string] {
	if d.preSessions.Has(key) {
		return d.preSessions
	}
	return d.sessions
}

// makeRoom evicts the least recently used pre-session when both pools
// together reach the limit. Hold mu across this check and the insertion.
func (d *Driver) makeRoom() {
	d.preSessions.DeleteExpired()
	if d.sessions.Len()+d.preSessions.Len() < d.maxEntries {
		return
	}
	d.preSessions.RangeBackwards(func(item *ttlcache.Item[string, string]) bool {
		d.preSessions.Delete(item.Key())
		return false
	})
}
