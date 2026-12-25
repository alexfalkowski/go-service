//go:build !linux || (!amd64 && !arm64)

package mount

import "github.com/alexfalkowski/go-service/v4/context"

// NewSampler returns a no-op sampler on platforms without filesystem sampling.
func NewSampler() Sampler {
	return noopSampler{}
}

type noopSampler struct{}

// Sample returns no filesystem readings.
func (noopSampler) Sample(context.Context) []Sample {
	return nil
}
