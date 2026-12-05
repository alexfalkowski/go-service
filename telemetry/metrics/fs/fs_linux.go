package fs

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/telemetry/attributes"
	"go.opentelemetry.io/otel/metric"
)

// Start registers capacity and usage metrics for writable Linux directory mounts
// with a /dev/ source, excluding FUSE. Each collection requests a fresh sample.
// A slow filesystem probe can outlive collection. Readers can reuse the last
// completed sample for up to two minutes while that probe is in flight.
func Start(provider metric.MeterProvider) error {
	meter := provider.Meter("github.com/alexfalkowski/go-service/v3/telemetry/metrics", metric.WithSchemaURL(attributes.SchemaURL))

	usage, err := attributes.NewFilesystemUsageObservable(meter)
	if err != nil {
		return err
	}

	limit, err := attributes.NewFilesystemLimitObservable(meter)
	if err != nil {
		return err
	}

	samples := sampler{fs: os.NewFS()}
	_, err = meter.RegisterCallback(func(ctx context.Context, observer metric.Observer) error {
		for _, mount := range samples.sample(ctx) {
			if err := ctx.Err(); err != nil {
				return err
			}
			attrs := []attributes.KeyValue{
				attributes.SystemFilesystemMountpointKey.String(mount.path),
				attributes.SystemDeviceNameKey.String(mount.device),
				attributes.SystemFilesystemModeKey.String("rw"),
				attributes.SystemFilesystemTypeKey.String(mount.fsType),
			}
			observeUsage := func(bytes int64, state attributes.KeyValue) {
				observer.ObserveInt64(usage.Inst(), bytes, metric.WithAttributes(append(attrs, state)...))
			}

			observer.ObserveInt64(limit.Inst(), mount.capacity, metric.WithAttributes(attrs...))
			observeUsage(mount.free, attributes.SystemFilesystemStateFree)
			observeUsage(mount.reserved, attributes.SystemFilesystemStateReserved)
			observeUsage(mount.capacity-mount.free-mount.reserved, attributes.SystemFilesystemStateUsed)
		}
		return ctx.Err()
	}, usage.Inst(), limit.Inst())

	return err
}
