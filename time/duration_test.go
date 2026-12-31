package time_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/encoding/json"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/stretchr/testify/require"
)

func TestMustParseDurationPanicsForInvalidInput(t *testing.T) {
	t.Parallel()

	require.Panics(t, func() { time.MustParseDuration("test") })
}

func TestDefaultTimeoutIsThirtySeconds(t *testing.T) {
	t.Parallel()

	require.Equal(t, 30*time.Second, time.DefaultTimeout)
}

func TestDurationTextRoundTrip(t *testing.T) {
	t.Parallel()

	duration := 5*time.Second + 250*time.Millisecond

	text, err := duration.MarshalText()
	require.NoError(t, err)
	require.Equal(t, "5.25s", bytes.String(text))

	var decoded time.Duration
	require.NoError(t, decoded.UnmarshalText(text))
	require.Equal(t, duration, decoded)
}

func TestDurationJSONRoundTrip(t *testing.T) {
	t.Parallel()

	duration := 3*time.Minute + 15*time.Second

	data, err := json.Marshal(duration)
	require.NoError(t, err)
	require.Equal(t, `"3m15s"`, bytes.String(data))

	var decoded time.Duration
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, duration, decoded)
}

func TestDurationTextRejectsInvalidValue(t *testing.T) {
	t.Parallel()

	var duration time.Duration

	text := []byte("not-a-duration")
	err := duration.UnmarshalText(text)
	require.Error(t, err)
	clear(text)
	require.ErrorContains(t, err, "not-a-duration")
}

func TestDurationJSONRejectsInvalidValue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{name: "null", input: "null"},
		{name: "number", input: "5"},
		{name: "object", input: "{}"},
		{name: "invalid string value", input: `"bad"`},
		{name: "malformed string", input: `"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var duration time.Duration

			err := json.Unmarshal([]byte(tt.input), &duration)
			require.Error(t, err)
		})
	}
}

func TestValidateSecondPrecision(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		duration time.Duration
		wantErr  bool
	}{
		{name: "negative", duration: -time.Second, wantErr: true},
		{name: "zero", wantErr: true},
		{name: "sub second", duration: 500 * time.Millisecond, wantErr: true},
		{name: "second", duration: time.Second},
		{name: "minute", duration: time.Minute},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := time.ValidateSecondPrecision(tt.duration)
			if tt.wantErr {
				require.ErrorIs(t, err, time.ErrInvalidSecondPrecision)
				return
			}

			require.NoError(t, err)
		})
	}
}

func TestDurationZeroValueEncodesAsZero(t *testing.T) {
	t.Parallel()

	var duration time.Duration

	text, err := duration.MarshalText()
	require.NoError(t, err)
	require.Equal(t, "0s", bytes.String(text))

	data, err := json.Marshal(duration)
	require.NoError(t, err)
	require.Equal(t, `"0s"`, bytes.String(data))
}
