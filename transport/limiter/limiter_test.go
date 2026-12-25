package limiter_test

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/limiter"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/stretchr/testify/require"
)

func TestConfigRejectsNegativeInterval(t *testing.T) {
	cfg := &limiter.Config{Interval: -time.Second}
	require.Error(t, test.Validator.Struct(cfg))

	cfg = &limiter.Config{Paths: map[string]limiter.PathConfig{"GET /users": {Interval: new(-time.Second)}}}
	require.Error(t, test.Validator.Struct(cfg))
}

func TestConfigRejectsEmptyPath(t *testing.T) {
	cfg := &limiter.Config{Paths: map[string]limiter.PathConfig{strings.Empty: {}}}
	require.Error(t, test.Validator.Struct(cfg))
}

func TestConfigGetMaxKeys(t *testing.T) {
	tests := []struct {
		cfg  *limiter.Config
		name string
		want uint64
	}{
		{name: "nil", want: limiter.DefaultMaxKeys},
		{name: "zero", cfg: &limiter.Config{}, want: limiter.DefaultMaxKeys},
		{name: "explicit", cfg: &limiter.Config{MaxKeys: 2}, want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.cfg.GetMaxKeys())
		})
	}
}

func TestPathConfigResolve(t *testing.T) {
	cfg := test.NewLimiterConfig("user-agent", "1m", 10)
	cfg.MaxKeys = 128
	cfg.Paths = map[string]limiter.PathConfig{
		"POST /users": {Kind: "user-id", Tokens: new(uint64(0))},
	}

	resolved := cfg.Paths["POST /users"].Resolve(cfg)
	require.Equal(t, &limiter.Config{Kind: "user-id", Interval: time.Minute, MaxKeys: 128}, resolved)
	require.Equal(t, "user-agent", cfg.Kind)
	require.Equal(t, uint64(10), cfg.Tokens)
}

func TestLimiterAllowsRequestsWithinQuota(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 0, Interval: time.Second}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)

	require.NoError(t, limiter.Close(t.Context()))
}

func TestNewLimiterRejectsTooLargeInterval(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 1, Interval: time.Duration(math.MaxInt64)}

	lim, err := limiter.NewLimiter(lc, m, config)
	require.Nil(t, lim)
	require.ErrorIs(t, err, limiter.ErrIntervalTooLarge)
}

func TestNewLimiterRejectsInvalidPathSettings(t *testing.T) {
	for _, tt := range []struct {
		name string
		path limiter.PathConfig
		want error
	}{
		{name: "unknown kind", path: limiter.PathConfig{Kind: "unknown"}, want: limiter.ErrMissingKey},
		{name: "interval too large", path: limiter.PathConfig{Interval: new(time.Duration(math.MaxInt64))}, want: limiter.ErrIntervalTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := test.NewLimiterConfig("user-id", "1m", 10)
			cfg.Paths = map[string]limiter.PathConfig{"POST /users": tt.path}

			lim, err := limiter.NewLimiter(signaltest.NewLifecycle(t), limiter.NewKeyMap(), cfg)
			require.Nil(t, lim)
			require.ErrorIs(t, err, tt.want)
			require.ErrorContains(t, err, "POST /users")
		})
	}
}

func TestTakeDecisionUsesIndependentPathQuotas(t *testing.T) {
	cfg := test.NewLimiterConfig("user-agent", "1m", 1)
	cfg.MaxKeys = 1
	cfg.Paths = map[string]limiter.PathConfig{
		"GET /users":  {Kind: "user-id"},
		"POST /users": {Kind: "user-id", MaxKeys: new(uint64(0))},
	}
	lim, err := limiter.NewLimiter(signaltest.NewLifecycle(t), limiter.NewKeyMap(), cfg)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, lim.Close(t.Context()))
	}()

	for _, tt := range []struct {
		name    string
		path    string
		user    string
		allowed bool
	}{
		{name: "first user", path: "GET /users", user: "one", allowed: true},
		{name: "same user exhausted", path: "GET /users", user: "one"},
		{name: "second user gets overflow", path: "GET /users", user: "two", allowed: true},
		{name: "inherited cap shares overflow", path: "GET /users", user: "three"},
		{name: "other method has its own quota", path: "POST /users", user: "one", allowed: true},
		{name: "other method admits second user", path: "POST /users", user: "two", allowed: true},
		{name: "zero cap restores default", path: "POST /users", user: "three", allowed: true},
		{name: "unmatched path has full quota", path: "GET /users/export", user: "one", allowed: true},
		{name: "unmatched paths share agent quota", path: "GET /reports", user: "two"},
	} {
		ctx := meta.WithAttributes(t.Context(),
			meta.WithServiceMethod(meta.Ignored(tt.path)),
			meta.WithUserID(meta.String(tt.user)),
			meta.WithUserAgent(meta.String("agent")),
		)
		decision, err := lim.TakeDecision(ctx)
		require.NoError(t, err, tt.name)
		require.Equal(t, tt.allowed, decision.Allowed(), tt.name)
		require.Equal(t, `"default";q=1;w=60`, decision.PolicyHeader(), tt.name)
	}
}

func TestTakeDecisionDistinguishesOmittedAndZeroPathSettings(t *testing.T) {
	cfg := test.NewLimiterConfig("user-agent", "1m", 10)
	cfg.Paths = map[string]limiter.PathConfig{
		"GET /users":  {},
		"POST /users": {Tokens: new(uint64(0)), Interval: new(time.Duration(0))},
	}
	lim, err := limiter.NewLimiter(signaltest.NewLifecycle(t), limiter.NewKeyMap(), cfg)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, lim.Close(t.Context()))
	}()

	ctx := meta.WithAttributes(t.Context(), meta.WithServiceMethod(meta.Ignored("GET /users")))
	decision, err := lim.TakeDecision(ctx)
	require.NoError(t, err)
	require.Equal(t, `"default";q=10;w=60`, decision.PolicyHeader())

	ctx = meta.WithAttributes(t.Context(), meta.WithServiceMethod(meta.Ignored("POST /users")))
	decision, err = lim.TakeDecision(ctx)
	require.NoError(t, err)
	require.Equal(t, `"default";q=1;w=1`, decision.PolicyHeader())
}

func TestTakeRejectsRequestsBeyondQuota(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 1, Interval: time.Second}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)
	defer func() {
		require.NoError(t, limiter.Close(t.Context()))
	}()

	first := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("first-agent")))
	second := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("second-agent")))

	ok, header, err := limiter.Take(first)

	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, `"default";r=0;t=1`, header)

	ok, header, err = limiter.Take(first)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, `"default";r=0;t=1`, header)

	ok, header, err = limiter.Take(second)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, `"default";r=0;t=1`, header)
}

func TestTakeDecisionIncludesRateLimitHeaders(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 2, Interval: 1500 * time.Millisecond}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)
	defer func() {
		require.NoError(t, limiter.Close(t.Context()))
	}()

	ctx := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("test-agent")))
	log, capture := test.NewCaptureLogger()
	ctx, job := log.Start(ctx, "request")
	decision, err := limiter.TakeDecision(ctx)

	require.NoError(t, err)
	require.True(t, decision.Allowed())
	require.Equal(t, `"default";r=1;t=2`, decision.Header())
	require.Equal(t, `"default";q=2;w=2`, decision.PolicyHeader())
	require.Equal(t, uint64(2), decision.ResetAfterSeconds())

	job.End()
	fields := capture.RequireSingleRecord(t).Group("limiter")
	require.Equal(t, uint64(1), fields["remaining"].Uint64())
	require.NotContains(t, fields, "rejected")
}

func TestTakeCapsActiveKeys(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 2, Interval: time.Second, MaxKeys: 1}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)
	defer func() {
		require.NoError(t, limiter.Close(t.Context()))
	}()

	first := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("first-agent")))
	second := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("second-agent")))
	third := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("third-agent")))
	fourth := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("fourth-agent")))

	ok, header, err := limiter.Take(first)
	require.NoError(t, err)
	require.True(t, ok, "first key should get an admitted bucket")
	require.Equal(t, `"default";r=1;t=1`, header)

	ok, header, err = limiter.Take(second)
	require.NoError(t, err)
	require.True(t, ok, "second key should take from the overflow bucket")
	require.Equal(t, `"default";r=1;t=1`, header)

	ok, header, err = limiter.Take(third)
	require.NoError(t, err)
	require.True(t, ok, "third key should share the overflow bucket")
	require.Equal(t, `"default";r=0;t=1`, header)

	ok, header, err = limiter.Take(fourth)
	require.NoError(t, err)
	require.False(t, ok, "fourth key should be denied by the exhausted overflow bucket")
	require.Equal(t, `"default";r=0;t=1`, header)

	ok, header, err = limiter.Take(first)
	require.NoError(t, err)
	require.True(t, ok, "admitted key should keep its independent bucket")
	require.Equal(t, `"default";r=0;t=1`, header)
}

func TestTakeSupportsCustomKeyKind(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{
		"tenant": meta.UserID,
	}
	config := &limiter.Config{Kind: "tenant", Tokens: 1, Interval: time.Second}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)
	defer func() {
		require.NoError(t, limiter.Close(t.Context()))
	}()

	first := meta.WithAttributes(t.Context(), meta.WithUserID(meta.String("first-tenant")))
	second := meta.WithAttributes(t.Context(), meta.WithUserID(meta.String("second-tenant")))

	t.Run("takes first tenant token", func(t *testing.T) {
		ok, header, err := limiter.Take(first)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, `"default";r=0;t=1`, header)
	})

	t.Run("denies exhausted tenant", func(t *testing.T) {
		ok, header, err := limiter.Take(first)
		require.NoError(t, err)
		require.False(t, ok)
		require.Equal(t, `"default";r=0;t=1`, header)
	})

	t.Run("uses independent bucket for second tenant", func(t *testing.T) {
		ok, header, err := limiter.Take(second)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, `"default";r=0;t=1`, header)
	})
}

func TestTakeRefillsBucketAfterConfiguredInterval(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 1, Interval: 25 * time.Millisecond}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)
	defer func() {
		require.NoError(t, limiter.Close(t.Context()))
	}()

	ctx := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("test-agent")))

	t.Run("takes initial token", func(t *testing.T) {
		ok, header, err := limiter.Take(ctx)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, `"default";r=0;t=1`, header)
	})

	t.Run("denies exhausted bucket", func(t *testing.T) {
		ok, header, err := limiter.Take(ctx)
		require.NoError(t, err)
		require.False(t, ok)
		require.Equal(t, `"default";r=0;t=1`, header)
	})

	t.Run("refills after interval", func(t *testing.T) {
		require.Eventually(t, func() bool {
			ok, _, err := limiter.Take(ctx)
			require.NoError(t, err)

			return ok
		}, time.Second.Duration(), (10 * time.Millisecond).Duration())
	})
}

func TestTakeUsesSingleBucketForEmptyKeys(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 1, Interval: time.Second}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)
	defer func() {
		require.NoError(t, limiter.Close(t.Context()))
	}()

	ok, header, err := limiter.Take(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, `"default";r=0;t=1`, header)

	ok, header, err = limiter.Take(meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.Blank())))
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, `"default";r=0;t=1`, header)

	ok, header, err = limiter.Take(meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("<empty>"))))
	require.NoError(t, err)
	require.True(t, ok, "raw reserved empty literal should use its own bucket")
	require.Equal(t, `"default";r=0;t=1`, header)
}

func TestTakeSupportsOversizedKeys(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 1, Interval: time.Second}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)
	defer func() {
		require.NoError(t, limiter.Close(t.Context()))
	}()

	first := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String(strings.Repeat("a", 1024))))
	second := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String(strings.Repeat("b", 1024))))

	ok, header, err := limiter.Take(first)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, `"default";r=0;t=1`, header)

	ok, header, err = limiter.Take(first)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, `"default";r=0;t=1`, header)

	ok, header, err = limiter.Take(second)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, `"default";r=0;t=1`, header)
}

func TestTakeDoesNotCollideOversizedKeysWithRawHashKeys(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 1, Interval: time.Second}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)
	defer func() {
		require.NoError(t, limiter.Close(t.Context()))
	}()

	oversized := strings.Repeat("a", 1024)
	sum := sha256.Sum256([]byte(oversized))
	rawHash := strings.Concat("sha256:", hex.EncodeToString(sum[:]))
	oversizedCtx := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String(oversized)))
	rawHashCtx := meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String(rawHash)))

	ok, header, err := limiter.Take(oversizedCtx)
	require.NoError(t, err)
	require.True(t, ok, "oversized key should take its own bucket")
	require.Equal(t, `"default";r=0;t=1`, header)

	ok, header, err = limiter.Take(rawHashCtx)
	require.NoError(t, err)
	require.True(t, ok, "raw hash-looking key should use its own bucket")
	require.Equal(t, `"default";r=0;t=1`, header)
}

func TestNewKeyMapReturnsIndependentLimiters(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		want meta.Value
	}{
		{
			name: "user-agent",
			ctx:  meta.WithAttributes(t.Context(), meta.WithUserAgent(meta.String("test-agent"))),
			want: meta.String("test-agent"),
		},
		{
			name: "ip",
			ctx:  meta.WithAttributes(t.Context(), meta.WithIPAddr(meta.String("192.0.2.1"))),
			want: meta.String("192.0.2.1"),
		},
		{
			name: "user-id",
			ctx:  meta.WithAttributes(t.Context(), meta.WithUserID(meta.String("test-user"))),
			want: meta.String("test-user"),
		},
		{
			name: "service-method",
			ctx:  meta.WithAttributes(t.Context(), meta.WithServiceMethod(meta.String("GET /users/{id}"))),
			want: meta.String("GET /users/{id}"),
		},
		{
			name: "transport-service-method",
			ctx: meta.WithAttributes(t.Context(),
				meta.WithTransport(meta.String("http")),
				meta.WithServiceMethod(meta.String("GET /users/{id}")),
			),
			want: meta.Ignored("http:GET /users/{id}"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := limiter.NewKeyMap()[tt.name]
			require.NotNil(t, key)
			require.Equal(t, tt.want, key(tt.ctx))
		})
	}
}

func TestLifecycleStopsLimiter(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 1, Interval: time.Second}
	config.Paths = map[string]limiter.PathConfig{"GET /users": {}}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)

	lc.RequireStart()
	lc.RequireStop()

	_, _, err = limiter.Take(t.Context())
	require.Error(t, err)

	ctx := meta.WithAttributes(t.Context(), meta.WithServiceMethod(meta.Ignored("GET /users")))
	_, _, err = limiter.Take(ctx)
	require.Error(t, err)
}

func TestLimiterHandlesMissingConfiguration(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{}
	config := &limiter.Config{Kind: "user-agent", Tokens: 0, Interval: time.Second}

	_, err := limiter.NewLimiter(lc, m, config)
	require.ErrorIs(t, err, limiter.ErrMissingKey)
}

func TestNewLimiterRejectsNilKeyFunction(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": nil}
	config := &limiter.Config{Kind: "user-agent", Tokens: 0, Interval: time.Second}

	_, err := limiter.NewLimiter(lc, m, config)
	require.ErrorIs(t, err, limiter.ErrMissingKey)
}

func TestLimiterAllowsRequestsWhenDisabled(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}

	limiter, err := limiter.NewLimiter(lc, m, nil)
	require.NoError(t, err)
	require.Nil(t, limiter)
}

func TestClosedLimiter(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	m := limiter.KeyMap{"user-agent": meta.UserAgent}
	config := &limiter.Config{Kind: "user-agent", Tokens: 0, Interval: time.Second}

	limiter, err := limiter.NewLimiter(lc, m, config)
	require.NoError(t, err)
	require.NotNil(t, limiter)

	require.NoError(t, limiter.Close(t.Context()))

	_, _, err = limiter.Take(t.Context())
	require.Error(t, err)
}
