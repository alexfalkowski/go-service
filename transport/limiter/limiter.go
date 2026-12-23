package limiter

import (
	"cmp"
	"math"
	"strconv"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-service/v3/transport/limiter/telemetry"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/sethvargo/go-limiter"
	"github.com/sethvargo/go-limiter/memorystore"
)

// limiterPolicy identifies the quota policy described by the RateLimit fields.
// The HTTPAPI draft uses "default" for a single default quota policy:
// https://datatracker.ietf.org/doc/html/draft-ietf-httpapi-ratelimit-headers#section-4
const limiterPolicy = "default"

// ErrMissingKey is returned when the configured key kind is not present in the KeyMap.
var ErrMissingKey = errors.New("limiter: missing key")

// ErrIntervalTooLarge is returned when the configured interval cannot be used safely.
var ErrIntervalTooLarge = errors.New("limiter: interval too large")

// NewLimiter constructs a Limiter using the configured key kind and interval/tokens settings.
//
// NewLimiter creates a default store and an independent store for each entry in [Config.Paths].
// Each store uses its effective key kind, token count, interval and key cap.
//
// Lifecycle behavior:
//   - OnStop: closes all stores via [Limiter.Close].
//
// Errors:
//   - Returns ErrMissingKey when a kind is not present in keys or maps to a nil KeyFunc.
//   - Returns ErrIntervalTooLarge when an interval would overflow internal key tracking TTLs.
//
// Notes:
//   - cfg.Interval is used directly as a typed duration decoded from config.
//     The underlying in-memory store applies its default 1s interval when cfg.Interval is 0.
//   - The underlying store constructor currently does not return an error (it is ignored).
func NewLimiter(lc signal.Lifecycle, keyMap KeyMap, cfg *Config) (*Limiter, error) {
	if !cfg.IsEnabled() {
		return nil, nil
	}

	l, err := newLimiter(keyMap, cfg)
	if err != nil {
		return nil, err
	}

	if len(cfg.Paths) > 0 {
		l.paths = make(map[string]*Limiter, len(cfg.Paths))
		for path, settings := range cfg.Paths {
			child, err := newLimiter(keyMap, settings.Resolve(cfg))
			if err != nil {
				return nil, errors.Join(errors.Prefix(path, err), l.Close(context.Background()))
			}

			l.paths[path] = child
		}
	}

	lc.Append(signal.Hook{
		OnStop: l.Close,
	})
	return l, nil
}

func newLimiter(keyMap KeyMap, cfg *Config) (*Limiter, error) {
	k, ok := keyMap[cfg.Kind]
	if !ok || k == nil {
		return nil, ErrMissingKey
	}

	sweepMinTTL := max(time.Hour.Duration(), cfg.Interval.Duration())
	sweepInterval := time.Hour.Duration()
	if sweepMinTTL > time.Duration(math.MaxInt64).Duration()-sweepInterval {
		return nil, ErrIntervalTooLarge
	}

	config := &memorystore.Config{
		Tokens:   cfg.Tokens,
		Interval: cfg.Interval.Duration(),
		// Keep buckets at least as long as the configured limiter window so long
		// intervals are not purged and reset before the window completes.
		SweepMinTTL:   sweepMinTTL,
		SweepInterval: sweepInterval,
	}
	store, _ := memorystore.New(config)
	limiter := &Limiter{
		store:  store,
		key:    k,
		window: limiterWindow(cfg.Interval),
		keys: &keys{
			values:        map[string]time.Time{},
			ttl:           time.Duration(sweepMinTTL + sweepInterval),
			sweepInterval: time.Duration(sweepInterval),
			maxKeys:       cfg.GetMaxKeys(),
		},
	}

	return limiter, nil
}

// Limiter enforces rate limits using a store and a KeyFunc used to derive per-request keys.
//
// Limits are enforced per derived key string (see KeyFunc/KeyMap). This limiter uses an in-memory
// store, so limits are process-local and are not shared across replicas.
type Limiter struct {
	paths  map[string]*Limiter
	key    KeyFunc
	keys   *keys
	store  limiter.Store
	window time.Duration
}

// HasPath reports whether path has its own quota, even if it inherits all settings.
func (l *Limiter) HasPath(path string) bool {
	return l.paths[path] != nil
}

// Take attempts to take a token for the key derived from ctx.
//
// It uses the same path selection as [Limiter.TakeDecision].
//
// Return values:
//   - ok: false when the rate limit is exceeded for the derived key, true otherwise.
//   - header: the RateLimit header value formatted as `"default";r=<remaining>;t=<reset_seconds>`.
//     The values represent the store-reported remaining tokens after this attempt and reset timing.
//   - error: any error returned by the underlying store.
//
// Note: callers are responsible for deciding how to surface the header value (e.g. in HTTP response headers).
func (l *Limiter) Take(ctx context.Context) (bool, string, error) {
	decision, err := l.TakeDecision(ctx)
	return decision.Allowed(), decision.Header(), err
}

// TakeDecision charges the quota matching [meta.ServiceMethod] or the default
// quota if there is no exact match. Only the selected quota consumes a token.
func (l *Limiter) TakeDecision(ctx context.Context) (Decision, error) {
	var quota *Limiter
	if len(l.paths) > 0 {
		quota = cmp.Or(l.paths[meta.ServiceMethod(ctx).Value()], l)
	} else {
		quota = l
	}

	tokens, remaining, reset, ok, err := quota.store.Take(ctx, quota.keys.storeKey(quota.key(ctx)))
	if err != nil {
		return Decision{}, err
	}

	observer := telemetry.FromContext(ctx)
	if ok {
		observer.Allowed(remaining)
	} else {
		observer.Denied(remaining)
	}

	resetAfter := resetAfter(reset)
	decision := Decision{
		allowed:      ok,
		header:       rateLimitHeader(remaining, durationSeconds(resetAfter)),
		policyHeader: rateLimitPolicyHeader(tokens, durationSeconds(quota.window)),
		resetAfter:   resetAfter,
	}
	return decision, nil
}

// Close closes the default store and all path stores.
//
// This is typically invoked automatically via the lifecycle hook installed by NewLimiter.
func (l *Limiter) Close(ctx context.Context) error {
	err := l.store.Close(ctx)
	for _, path := range l.paths {
		err = errors.Join(err, path.store.Close(ctx))
	}
	return err
}

func rateLimitHeader(remaining, resetAfter uint64) string {
	return strings.Concat(
		`"`,
		limiterPolicy,
		`";r=`,
		strconv.FormatUint(remaining, 10),
		";t=",
		strconv.FormatUint(resetAfter, 10),
	)
}

func rateLimitPolicyHeader(tokens, window uint64) string {
	return strings.Concat(
		`"`,
		limiterPolicy,
		`";q=`,
		strconv.FormatUint(tokens, 10),
		";w=",
		strconv.FormatUint(window, 10),
	)
}

func limiterWindow(interval time.Duration) time.Duration {
	if interval <= 0 {
		return time.Second
	}

	return interval
}

func resetAfter(reset uint64) time.Duration {
	now := uint64(time.Now().UnixNano())
	if reset <= now {
		return 0
	}

	//nolint:gosec // Reset delay is bounded by the validated limiter interval from the internal store.
	return time.Duration(reset - now)
}

func durationSeconds(duration time.Duration) uint64 {
	if duration <= 0 {
		return 0
	}

	seconds := uint64(duration / time.Second)
	if duration%time.Second != 0 {
		seconds++
	}

	return seconds
}
