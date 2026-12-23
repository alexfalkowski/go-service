package breaker_test

import (
	"testing"
	"testing/synctest"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-service/v3/transport/http/breaker"
	"github.com/stretchr/testify/require"
)

func TestRoundTripperDoesNotOpenOnCallerCancellation(t *testing.T) {
	rt := breaker.NewRoundTripper(
		&test.ErrorRoundTripper{Err: context.Canceled},
		breaker.WithSettings(breaker.Settings{
			ReadyToTrip: func(counts breaker.Counts) bool {
				return counts.ConsecutiveFailures >= 1
			},
		}),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, context.Canceled)

	res, err = rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, context.Canceled)
	require.NotErrorIs(t, err, breaker.ErrOpenState)
}

func TestRoundTripperDoesNotOpenOnExpiredCallerDeadline(t *testing.T) {
	calls := 0
	rt := breaker.NewRoundTripper(
		test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			if err := req.Context().Err(); err != nil {
				return nil, err
			}

			return test.ResponseWithStatus(http.StatusOK), nil
		}),
		breaker.WithSettings(breaker.Settings{
			ReadyToTrip: func(counts breaker.Counts) bool {
				return counts.ConsecutiveFailures >= 1
			},
		}),
	)
	expired, cancel := context.WithTimeout(t.Context(), 0)
	t.Cleanup(cancel)
	<-expired.Done()
	expiredRequest, err := http.NewRequestWithContext(expired, http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(expiredRequest)
	require.Nil(t, res)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	liveRequest, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)
	res, err = rt.RoundTrip(liveRequest)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.NoError(t, res.Body.Close())
	require.Equal(t, 2, calls)
}

func TestRoundTripperOpensOnDeadlineAfterTransportStarts(t *testing.T) {
	rt := breaker.NewRoundTripper(
		&test.ErrorRoundTripper{Err: context.DeadlineExceeded},
		breaker.WithSettings(breaker.Settings{
			ReadyToTrip: func(counts breaker.Counts) bool {
				return counts.ConsecutiveFailures >= 1
			},
		}),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	res, err = rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, breaker.ErrOpenState)
}

func TestRoundTripperOpensOnTransportError(t *testing.T) {
	transportErr := errors.New("transport unavailable")
	rt := breaker.NewRoundTripper(
		&test.ErrorRoundTripper{Err: transportErr},
		breaker.WithSettings(breaker.Settings{
			ReadyToTrip: func(counts breaker.Counts) bool {
				return counts.ConsecutiveFailures >= 1
			},
		}),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, transportErr)

	res, err = rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, breaker.ErrOpenState)
	require.Equal(t, http.StatusServiceUnavailable, status.Code(err))
}

func TestRoundTripperClosesBodyWhenBreakerIsOpen(t *testing.T) {
	rt := breaker.NewRoundTripper(
		&test.StatusRoundTripper{Status: http.StatusInternalServerError},
		breaker.WithSettings(breaker.Settings{
			ReadyToTrip: func(counts breaker.Counts) bool {
				return counts.ConsecutiveFailures >= 1
			},
		}),
	)
	first, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(first)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	body := &test.TrackedBody{Reader: strings.NewReader("body")}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", body)
	require.NoError(t, err)

	res, err = rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, breaker.ErrOpenState)
	require.True(t, body.Closed)
}

func TestRoundTripperMapsHalfOpenProbeSaturationToTooManyRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		transportErr := errors.New("transport unavailable")
		failed := false
		rt := breaker.NewRoundTripper(
			test.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
				if !failed {
					failed = true
					return nil, transportErr
				}

				close(started)
				<-release

				return test.ResponseWithStatus(http.StatusOK), nil
			}),
			breaker.WithSettings(breaker.Settings{
				MaxRequests: 1,
				Timeout:     time.Millisecond.Duration(),
				ReadyToTrip: func(counts breaker.Counts) bool {
					return counts.ConsecutiveFailures >= 1
				},
			}),
		)
		first, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
		require.NoError(t, err)
		res, err := rt.RoundTrip(first)
		require.Nil(t, res)
		require.ErrorIs(t, err, transportErr)

		<-time.After(10 * time.Millisecond)

		probe, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
		require.NoError(t, err)
		probeErr := make(chan error, 1)
		go func() {
			res, err := rt.RoundTrip(probe)
			if res != nil {
				_ = res.Body.Close()
			}
			probeErr <- err
		}()
		<-started

		log, capture := test.NewCaptureLogger()
		ctx, job := log.Start(t.Context(), "probe")
		saturated, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com", http.NoBody)
		require.NoError(t, err)
		res, err = rt.RoundTrip(saturated)
		require.Nil(t, res)
		require.ErrorIs(t, err, breaker.ErrTooManyRequests)
		require.Equal(t, http.StatusTooManyRequests, status.Code(err))

		close(release)
		require.NoError(t, <-probeErr)

		job.EndWithError(err)
		fields := capture.RequireSingleRecord(t).Group("breaker")
		require.Equal(t, int64(1), fields["rejected"].Int64())
		require.NotContains(t, fields, "open")
	})
}

func TestRoundTripperOpensOnFailureStatus(t *testing.T) {
	rt := breaker.NewRoundTripper(
		&test.StatusRoundTripper{Status: http.StatusInternalServerError},
		breaker.WithSettings(breaker.Settings{
			ReadyToTrip: func(counts breaker.Counts) bool {
				return counts.ConsecutiveFailures >= 1
			},
		}),
		breaker.WithFailureStatuses(http.StatusInternalServerError),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, res.StatusCode)

	res, err = rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, breaker.ErrOpenState)
}

func TestRoundTripperIsolatesBreakersByHost(t *testing.T) {
	transportErr := errors.New("transport unavailable")
	calls := make(map[string]int)
	rt := breaker.NewRoundTripper(
		test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			calls[req.URL.Host]++
			if req.URL.Host == "broken.example" {
				return nil, transportErr
			}

			return test.ResponseWithStatus(http.StatusOK), nil
		}),
		breaker.WithSettings(breaker.Settings{
			ReadyToTrip: func(counts breaker.Counts) bool {
				return counts.ConsecutiveFailures >= 1
			},
		}),
	)

	t.Run("opens breaker for failing host", func(t *testing.T) {
		brokenReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://broken.example", http.NoBody)
		require.NoError(t, err)
		res, err := rt.RoundTrip(brokenReq)
		require.Nil(t, res)
		require.ErrorIs(t, err, transportErr)
	})

	t.Run("allows different host", func(t *testing.T) {
		healthyReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://healthy.example", http.NoBody)
		require.NoError(t, err)
		res, err := rt.RoundTrip(healthyReq)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, res.StatusCode)
		require.NoError(t, res.Body.Close())
	})

	t.Run("rejects failing host without transport call", func(t *testing.T) {
		openReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://broken.example", http.NoBody)
		require.NoError(t, err)
		res, err := rt.RoundTrip(openReq)
		require.Nil(t, res)
		require.ErrorIs(t, err, breaker.ErrOpenState)
		require.Equal(t, 1, calls["broken.example"])
		require.Equal(t, 1, calls["healthy.example"])
	})
}

func TestRoundTripperCountsFailureStatusWithCustomIsSuccessful(t *testing.T) {
	rt := breaker.NewRoundTripper(
		&test.StatusRoundTripper{Status: http.StatusInternalServerError},
		breaker.WithSettings(breaker.Settings{
			ReadyToTrip: func(counts breaker.Counts) bool {
				return counts.ConsecutiveFailures >= 1
			},
			IsSuccessful: func(error) bool {
				return true
			},
		}),
		breaker.WithFailureStatuses(http.StatusInternalServerError),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, res.StatusCode)

	res, err = rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, breaker.ErrOpenState)
}

func TestRoundTripperNilFailureStatusFuncUsesDefault(t *testing.T) {
	rt := breaker.NewRoundTripper(
		&test.StatusRoundTripper{Status: http.StatusInternalServerError},
		breaker.WithSettings(breaker.Settings{
			ReadyToTrip: func(counts breaker.Counts) bool {
				return counts.ConsecutiveFailures >= 1
			},
		}),
		breaker.WithFailureStatusFunc(nil),
	)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, res.StatusCode)

	res, err = rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, breaker.ErrOpenState)
}
