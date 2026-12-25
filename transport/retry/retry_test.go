package retry_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/retry"
	"github.com/stretchr/testify/require"
)

func TestNewBackoffProducesStrategyDelays(t *testing.T) {
	base := 100 * time.Millisecond

	tests := []struct {
		name     string
		strategy string
		want     []time.Duration
	}{
		{name: "empty defaults to constant", strategy: "", want: []time.Duration{base, base, base}},
		{name: "constant", strategy: "constant", want: []time.Duration{base, base, base}},
		{name: "unknown defaults to constant", strategy: "bogus", want: []time.Duration{base, base, base}},
		{name: "exponential", strategy: "exponential", want: []time.Duration{base, 2 * base, 4 * base}},
		{name: "fibonacci", strategy: "fibonacci", want: []time.Duration{base, base, 2 * base, 3 * base, 5 * base}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backoff := retry.NewBackoff(tt.strategy, base)

			for attempt, want := range tt.want {
				next, stop := backoff(uint64(attempt))

				require.False(t, stop, "strategy backoff should not stop before max retries")
				require.Equal(t, want, time.Duration(next))
			}
		})
	}
}

func TestWithCappedDurationBoundsGrowingBackoff(t *testing.T) {
	backoff := retry.WithCappedDuration(4*time.Millisecond, retry.NewBackoff("exponential", time.Millisecond))

	want := []time.Duration{time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond, 4 * time.Millisecond}
	for attempt, duration := range want {
		next, stop := backoff(uint64(attempt))

		require.False(t, stop, "capped backoff should not stop before max retries")
		require.Equal(t, duration, time.Duration(next))
	}
}

func TestWithJitterPercentBoundsBackoff(t *testing.T) {
	backoff := retry.WithJitterPercent(20, retry.NewBackoff("constant", 100*time.Millisecond))

	durations := map[time.Duration]struct{}{}
	for range 100 {
		next, stop := backoff(0)
		duration := time.Duration(next)

		require.False(t, stop, "jittered constant backoff should not stop")
		require.GreaterOrEqual(t, duration, 80*time.Millisecond, "jittered backoff should stay above -20%%")
		require.LessOrEqual(t, duration, 120*time.Millisecond, "jittered backoff should stay below +20%%")

		durations[duration] = struct{}{}
	}

	require.Greater(t, len(durations), 1, "jittered backoff should decorrelate repeated delays")
}
