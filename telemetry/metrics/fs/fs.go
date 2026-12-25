package fs

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics/fs/internal/mount"
	"go.opentelemetry.io/otel/metric"
)

// Sample describes one writable mount and its capacity, available space and reserved space in bytes.
// MountPoint, Device and FSType must be valid UTF-8.
type Sample = mount.Sample

// Sampler supplies a read-only slice of filesystem samples for each collection.
// Sample runs synchronously and may be called concurrently. Implementations
// must honor context cancellation and bound their work even without a deadline.
type Sampler = mount.Sampler

// Start registers filesystem capacity and usage metrics on meter.
// On Linux amd64 and arm64 it covers writable directory mounts with a /dev/ source, excluding FUSE.
// On other platforms it registers the instruments but reports no samples.
//
// Each collection requests a fresh sample.
// A slow filesystem probe can outlive collection. Readers can reuse the last
// completed sample for up to two minutes while that probe is in flight.
func Start(meter metric.Meter) error {
	return StartWithSampler(meter, mount.NewSampler())
}

// StartWithSampler registers the same metrics as Start using the supplied sampler.
// The sampler is responsible for its own timeouts and any snapshot reuse.
// Each sample must identify a distinct mount and have nonnegative byte counts
// with Available + Reserved no greater than Capacity.
func StartWithSampler(meter metric.Meter, sampler Sampler) error {
	usage, err := attributes.NewFilesystemUsageObservable(meter)
	if err != nil {
		return err
	}

	limit, err := attributes.NewFilesystemLimitObservable(meter)
	if err != nil {
		return err
	}

	observables := []metric.Observable{usage.Inst(), limit.Inst()}
	_, err = meter.RegisterCallback(func(ctx context.Context, observer metric.Observer) error {
		for _, m := range sampler.Sample(ctx) {
			if err := ctx.Err(); err != nil {
				return err
			}

			attrs := []attributes.KeyValue{
				attributes.SystemFilesystemMountpointKey.String(m.MountPoint),
				attributes.SystemDeviceNameKey.String(m.Device),
				attributes.SystemFilesystemModeKey.String("rw"),
				attributes.SystemFilesystemTypeKey.String(m.FSType),
			}
			used := m.Capacity - m.Available - m.Reserved

			observer.ObserveInt64(limit.Inst(), m.Capacity, metric.WithAttributes(attrs...))
			observer.ObserveInt64(usage.Inst(), m.Available, metric.WithAttributes(append(attrs, attributes.SystemFilesystemStateFree)...))
			observer.ObserveInt64(usage.Inst(), m.Reserved, metric.WithAttributes(append(attrs, attributes.SystemFilesystemStateReserved)...))
			observer.ObserveInt64(usage.Inst(), used, metric.WithAttributes(append(attrs, attributes.SystemFilesystemStateUsed)...))
		}

		return ctx.Err()
	}, observables...)
	return err
}
