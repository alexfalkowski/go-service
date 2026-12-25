//go:build linux && (amd64 || arm64)

package mount

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-sync"
)

// NewSampler creates a sampler that runs at most one filesystem scan at a time.
// While a scan is in flight, callers can reuse samples up to two minutes old.
func NewSampler() Sampler {
	return &scanner{}
}

type scanner struct {
	latest  sync.Pointer[snapshot]
	running sync.Bool
}

type snapshot struct {
	started time.Time
	mounts  []Sample
}

// Sample waits for a fresh scan or returns the most recent usable snapshot.
func (s *scanner) Sample(ctx context.Context) []Sample {
	// Linux pathname lookup and statfs can block beyond the reader's deadline.
	// A later scrape never queues a second probe while the worker is active.
	if ctx.Err() != nil {
		return nil
	}

	if s.running.CompareAndSwap(false, true) {
		done := make(chan struct{})
		go func() {
			started := time.Now()
			s.latest.Store(&snapshot{started: started, mounts: readMounts()})
			s.running.Store(false)
			close(done)
		}()

		wait := 100 * time.Millisecond
		if deadline, ok := ctx.Deadline(); ok {
			wait = min(wait, time.Until(deadline)/2)
		}
		select {
		case <-done:
		case <-time.After(wait):
		case <-ctx.Done():
			return nil
		}
	}

	if last := s.latest.Load(); last != nil && time.Since(last.started) <= 2*time.Minute {
		return last.mounts
	}
	return nil
}
