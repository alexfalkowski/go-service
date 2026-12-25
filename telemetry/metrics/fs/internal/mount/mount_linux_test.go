//go:build linux && (amd64 || arm64)

package mount_test

import (
	"math"
	"testing"

	"github.com/alexfalkowski/go-linux/v7/file"
	"github.com/alexfalkowski/go-linux/v7/procfs"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics/fs/internal/mount"
	"github.com/stretchr/testify/require"
)

func TestReadSamplesChecksDirectoryAndMountID(t *testing.T) {
	dir := t.TempDir()
	f, err := os.CreateTemp(dir, "file-*")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, f.Close()) })

	// The file and its parent share a mount ID, so only the path type differs.
	stat, err := file.Stat(f, file.MaskMountID)
	require.NoError(t, err)
	require.NotZero(t, stat.Mask&file.MaskMountID)

	disk := procfs.MountInfo{
		ID:         int(stat.MountID), //nolint:gosec // MaskMountID returns a 32-bit mount ID on these 64-bit targets.
		MountPoint: dir,
		Source:     "/dev/vda",
		Filesystem: "ext4",
		Options:    map[string]string{"rw": ""},
	}
	regular := disk
	regular.MountPoint = f.Name()
	samples := mount.ReadSamples([]procfs.MountInfo{disk, regular})
	require.Len(t, samples, 1)
	require.Equal(t, dir, samples[0].MountPoint)

	disk.ID++
	require.Empty(t, mount.ReadSamples([]procfs.MountInfo{disk}))
}

func TestScanWritableDisks(t *testing.T) {
	rw := map[string]string{"rw": ""}
	mounts := []procfs.MountInfo{
		{MountPoint: "/proc", Source: "proc", Filesystem: "proc", Options: rw},
		{MountPoint: "/fuse", Source: "/dev/vda", Filesystem: "fuseblk", Options: rw},
		{MountPoint: "/ro", Source: "/dev/vdb", Filesystem: "ext4", Options: map[string]string{"ro": ""}},
		{MountPoint: "/data", Source: "/dev/old", Filesystem: "ext4", Options: rw},
		{MountPoint: "/data", Source: "/dev/vdc", Filesystem: "ext4", Options: rw},
		{MountPoint: "/data", Source: "/dev/vdc", Filesystem: "ext4", Options: rw},
		{MountPoint: "/mirror\xff", Source: "/dev/vdc", Filesystem: "ext4", Options: rw},
	}
	samples := mount.Scan(mounts, func(info procfs.MountInfo) (file.FilesystemStats, bool) {
		return file.FilesystemStats{
			Blocks: 10, FreeBlocks: 4, AvailableBlocks: 3, FragmentSize: 1024, BlockSize: 4096,
		}, info.Source != "/dev/old"
	})

	require.ElementsMatch(t, []mount.Sample{
		{MountPoint: "/data", Device: "/dev/vdc", FSType: "ext4", Capacity: 10240, Available: 3072, Reserved: 1024},
		{MountPoint: `"/mirror\xff"`, Device: "/dev/vdc", FSType: "ext4", Capacity: 10240, Available: 3072, Reserved: 1024},
	}, samples)
}

func TestScanSpaceLimits(t *testing.T) {
	mounts := []procfs.MountInfo{
		{MountPoint: "/data", Source: "/dev/vda", Filesystem: "ext4", Options: map[string]string{"rw": ""}},
	}
	scan := func(stats file.FilesystemStats) []mount.Sample {
		return mount.Scan(mounts, func(procfs.MountInfo) (file.FilesystemStats, bool) {
			return stats, true
		})
	}

	// With no fragment size, the block size determines the largest reportable capacity.
	const blocks = math.MaxInt64 / 4096
	samples := scan(file.FilesystemStats{Blocks: blocks, BlockSize: 4096})
	require.Len(t, samples, 1)
	require.Equal(t, int64(blocks*4096), samples[0].Capacity)

	for name, stats := range map[string]file.FilesystemStats{
		"capacity overflows int64": {Blocks: blocks + 1, BlockSize: 4096},
		"missing block size":       {Blocks: 1},
		"available exceeds free":   {Blocks: 5, FreeBlocks: 2, AvailableBlocks: 3, FragmentSize: 4096},
		"free exceeds capacity":    {Blocks: 5, FreeBlocks: 6, FragmentSize: 4096},
		"read-only filesystem":     {Blocks: 5, FragmentSize: 4096, Flags: file.FilesystemReadOnly},
	} {
		t.Run(name, func(t *testing.T) {
			require.Empty(t, scan(stats))
		})
	}
}
