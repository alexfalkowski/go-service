package fs_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics/fs"
	"github.com/stretchr/testify/require"
)

func TestFilesystemMetrics(t *testing.T) {
	reader := test.EnableMetricsReader(t)
	meter := metrics.NewMeter(test.Name, test.Version, metrics.GetMeterProvider())
	samples := sampler{
		{MountPoint: "/data", Device: "/dev/vda", FSType: "ext4", Capacity: 100, Available: 30, Reserved: 5},
		{MountPoint: "/staging", Device: "/dev/vdb", FSType: "xfs", Capacity: 200, Available: 80},
	}
	require.NoError(t, fs.StartWithSampler(meter, &samples))

	var result metrics.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &result))
	require.Len(t, result.ScopeMetrics, 1)

	type point struct {
		name, path, device, fsType, state string
		bytes                             int64
	}
	var got []point
	for _, m := range result.ScopeMetrics[0].Metrics {
		require.Equal(t, "By", m.Unit, m.Name)
		sum, ok := m.Data.(metrics.Sum[int64])
		require.True(t, ok, "%s must report a sum", m.Name)
		for _, p := range sum.DataPoints {
			labels := make(map[attributes.Key]string)
			for _, attr := range p.Attributes.ToSlice() {
				labels[attr.Key] = attr.Value.AsString()
			}
			require.Equal(t, "rw", labels[attributes.SystemFilesystemModeKey], m.Name)
			got = append(got, point{
				m.Name, labels[attributes.SystemFilesystemMountpointKey], labels[attributes.SystemDeviceNameKey],
				labels[attributes.SystemFilesystemTypeKey], labels[attributes.SystemFilesystemStateKey], p.Value,
			})
		}
	}

	const (
		limit = "system.filesystem.limit"
		usage = "system.filesystem.usage"
	)
	require.ElementsMatch(t, []point{
		{limit, "/data", "/dev/vda", "ext4", "", 100},
		{usage, "/data", "/dev/vda", "ext4", "free", 30},
		{usage, "/data", "/dev/vda", "ext4", "reserved", 5},
		{usage, "/data", "/dev/vda", "ext4", "used", 65},
		{limit, "/staging", "/dev/vdb", "xfs", "", 200},
		{usage, "/staging", "/dev/vdb", "xfs", "free", 80},
		{usage, "/staging", "/dev/vdb", "xfs", "reserved", 0},
		{usage, "/staging", "/dev/vdb", "xfs", "used", 120},
	}, got)

	samples = nil
	require.Empty(t, test.MetricNames(t, reader), "removed mounts must disappear on the next collection")
}

type sampler []fs.Sample

// Sample returns the mounts for the current collection.
func (s *sampler) Sample(context.Context) []fs.Sample {
	return *s
}
