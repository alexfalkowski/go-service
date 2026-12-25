package fs_test

import (
	"maps"
	"strconv"
	"testing"
	"unicode/utf8"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/prometheus/procfs"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestFilesystemMetrics(t *testing.T) {
	reader := newFilesystemReader(t)
	collect := func() reading {
		before := visibleMounts(t)
		var result metrics.ResourceMetrics
		require.NoError(t, reader.Collect(t.Context(), &result))
		return reading{
			before: before, after: visibleMounts(t),
			limits: filesystemPointsByMount(t, result, "system.filesystem.limit"),
			usage:  filesystemPointsByMount(t, result, "system.filesystem.usage"),
		}
	}

	first := collect()
	t.Run("excludes file mounts", func(t *testing.T) {
		first.checkExcluded(t, first.before.files, first.after.files)
	})
	t.Run("excludes virtual mounts", func(t *testing.T) {
		first.checkExcluded(t, first.before.virtual, first.after.virtual)
	})

	t.Run("reports capacity and usage", func(t *testing.T) {
		if len(first.before.disks) == 0 {
			t.Skip("no writable disk-backed directory mounts")
		}

		// Share each live collection across mounts, including retries on busy disks.
		var readings []reading
		for _, sample := range []reading{first, collect(), collect()} {
			// The first scan can still be in flight on a host with many mounts.
			if len(sample.limits.byMount) != 0 || sample.limits.overflow {
				readings = append(readings, sample)
			}
		}
		if len(readings) == 0 && len(first.after.disks) == 0 {
			t.Skip("disk mounts disappeared during collection")
		}
		require.NotEmpty(t, readings, "no filesystem capacity series for visible writable disks")
		for path, disk := range first.before.disks {
			t.Run(path, func(t *testing.T) {
				checkDiskUsage(t, readings, path, disk.id)
			})
		}
	})
}

type reading struct {
	limits, usage mountPoints
	before, after mountFixtures
}

func (r reading) checkExcluded(t *testing.T, before, after []string) {
	t.Helper()

	checked := false
	for _, path := range before {
		if slices.Contains(after, path) {
			require.NotContains(t, r.limits.byMount, path)
			require.NotContains(t, r.usage.byMount, path)
			checked = true
		}
	}
	if !checked {
		t.Skip("no matching mount remained visible across collection")
	}
}

func checkDiskUsage(t *testing.T, readings []reading, path, id string) {
	t.Helper()

	var got, want map[string]uint64
	for _, r := range readings {
		before, after := r.before.disks[path], r.after.disks[path]
		if before.id != id || after.id != id {
			continue
		}
		capacity, states := r.limits.byMount[path], r.usage.byMount[path]
		if r.limits.overflowed(path, 1) || r.usage.overflowed(path, 3) {
			continue
		}
		require.Len(t, capacity, 1)
		if before.capacity == after.capacity {
			require.EqualValues(t, before.capacity, capacity[0].Value)
		}
		values := usageStates(t, path, states)
		require.EqualValues(t, capacity[0].Value, values["free"]+values["reserved"]+values["used"])

		if before == after {
			got = values
			want = map[string]uint64{
				"free":     before.available,
				"reserved": before.free - before.available,
				"used":     before.capacity - before.free,
			}
			if maps.Equal(got, want) {
				return
			}
		}
	}
	if want == nil {
		t.Skip("no stable, fully represented mount sample for exact byte counts")
	}
	require.Equal(t, want, got, "exported bytes disagree with the kernel")
}

func usageStates(t *testing.T, path string, points []metrics.DataPoint[int64]) map[string]uint64 {
	t.Helper()

	require.Len(t, points, 3, "usage series for %s", path)
	states := map[string]uint64{}
	for _, point := range points {
		state, ok := point.Attributes.Value(attributes.SystemFilesystemStateKey)
		require.True(t, ok, "usage series for %s must identify its filesystem state", path)
		if value := point.Value; value >= 0 {
			states[state.AsString()] = uint64(value)
		} else {
			t.Fatalf("%s bytes on %s must be nonnegative, got %d", state.AsString(), path, value)
		}
	}
	require.ElementsMatch(t, []string{"free", "reserved", "used"}, slices.Collect(maps.Keys(states)), "usage states of %s", path)
	return states
}

func newFilesystemReader(t *testing.T) metrics.Reader {
	t.Helper()

	lifecycle := signaltest.NewLifecycle(t)
	reader := metrics.NewManualReader()
	metrics.NewMeterProvider(metrics.MeterProviderParams{
		Lifecycle:   lifecycle,
		Reader:      reader,
		Config:      &metrics.Config{},
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	})
	t.Cleanup(lifecycle.RequireStop)
	lifecycle.RequireStart()
	return reader
}

type mountPoints struct {
	byMount  map[string][]metrics.DataPoint[int64]
	overflow bool
}

func (m mountPoints) overflowed(path string, count int) bool {
	return m.overflow && len(m.byMount[path]) < count
}

func filesystemPointsByMount(t *testing.T, result metrics.ResourceMetrics, name string) mountPoints {
	t.Helper()

	points := mountPoints{byMount: make(map[string][]metrics.DataPoint[int64])}
	for _, scope := range result.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != name {
				continue
			}
			require.Equal(t, metrics.ScopeName, scope.Scope.Name)
			require.Equal(t, attributes.SchemaURL, scope.Scope.SchemaURL)
			require.Equal(t, "By", m.Unit)
			sum, ok := m.Data.(metrics.Sum[int64])
			require.True(t, ok, "%s must report a sum", name)
			for _, point := range sum.DataPoints {
				if overflow, ok := point.Attributes.Value("otel.metric.overflow"); ok && overflow.AsBool() {
					points.overflow = true
					continue
				}
				mount, ok := point.Attributes.Value(attributes.SystemFilesystemMountpointKey)
				require.True(t, ok, "%s series must identify its mount point", name)
				path := mount.AsString()
				require.True(t, utf8.ValidString(path))
				if strings.HasPrefix(path, `"`) {
					raw, err := strconv.Unquote(path)
					require.NoError(t, err)
					path = raw
				}
				points.byMount[path] = append(points.byMount[path], point)
			}
		}
	}
	return points
}

type diskSpace struct {
	id        string
	capacity  uint64
	free      uint64
	available uint64
}

type mountFixtures struct {
	disks          map[string]diskSpace
	files, virtual []string
}

func visibleMounts(t *testing.T) mountFixtures {
	t.Helper()

	table, err := test.FS.VFS.ReadFile("/proc/self/mountinfo")
	require.NoError(t, err)
	proc, err := procfs.Self()
	require.NoError(t, err)

	decode := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	fixtures := mountFixtures{disks: make(map[string]diskSpace)}
	for line := range strings.SplitSeq(string(table), "\n") {
		fields := slices.Collect(strings.SplitSeq(line, " "))
		sep := slices.Index(fields, "-")
		if sep < 6 || len(fields) < sep+4 {
			continue
		}
		fsType, source := fields[sep+1], fields[sep+2]
		disk := strings.HasPrefix(source, "/dev/") && slices.Contains([]string{"btrfs", "ext4", "xfs"}, fsType) &&
			slices.Contains(slices.Collect(strings.SplitSeq(fields[5], ",")), "rw")
		virtual := !strings.HasPrefix(source, "/dev/") && slices.Contains([]string{"proc", "sysfs", "tmpfs"}, fsType)
		if !disk && !virtual {
			continue
		}

		path := decode.Replace(fields[4])
		fd, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
		if err != nil {
			continue
		}
		fixtures.inspect(proc, fd, fields[0], path, disk)
		unix.Close(fd)
	}
	return fixtures
}

func (f *mountFixtures) inspect(proc procfs.Proc, fd int, id, path string, writableDisk bool) {
	info, err := proc.FDInfo(strconv.Itoa(fd))
	if err != nil || info.MntID != id {
		return
	}
	var file unix.Stat_t
	if unix.Fstat(fd, &file) != nil {
		return
	}
	if file.Mode&unix.S_IFMT != unix.S_IFDIR {
		f.files = append(f.files, path)
		return
	}
	if !writableDisk {
		f.virtual = append(f.virtual, path)
		return
	}

	var stat unix.Statfs_t
	if unix.Fstatfs(fd, &stat) != nil || stat.Flags&unix.ST_RDONLY != 0 || stat.Frsize <= 0 {
		return
	}
	size := uint64(stat.Frsize)
	f.disks[path] = diskSpace{id: id, capacity: stat.Blocks * size, free: stat.Bfree * size, available: stat.Bavail * size}
}
