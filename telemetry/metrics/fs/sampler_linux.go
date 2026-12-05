package fs

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-sync"
)

type snapshot struct {
	started time.Time
	mounts  []mountSample
}

type sampler struct {
	fs      *os.FS
	latest  sync.Pointer[snapshot]
	running sync.Bool
}

func (s *sampler) sample(ctx context.Context) []mountSample {
	// Linux pathname lookup and statfs can block beyond the reader's deadline.
	// A later scrape never queues a second probe while the worker is active.
	if ctx.Err() != nil {
		return nil
	}

	if s.running.CompareAndSwap(false, true) {
		done := make(chan struct{})
		go func() {
			started := time.Now()
			s.latest.Store(&snapshot{started: started, mounts: readMounts(s.fs)})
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
