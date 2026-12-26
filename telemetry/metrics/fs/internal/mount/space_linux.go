//go:build linux && (amd64 || arm64)

package mount

import (
	"math"

	"github.com/alexfalkowski/go-linux/v7/file"
	"github.com/alexfalkowski/go-linux/v7/procfs"
	"github.com/alexfalkowski/go-service/v4/os"
)

func readSpace(root *os.File, info procfs.MountInfo) (file.FilesystemStats, bool) {
	dir, err := file.OpenAt(root, info.MountPoint, file.OpenOptions{Flags: file.Path | file.Directory})
	if err != nil {
		return file.FilesystemStats{}, false
	}
	defer dir.Close()

	// A mount can disappear after discovery. Check the opened directory's mount ID
	// so we do not report the underlying filesystem under the removed mount.
	stat, err := file.Stat(dir, file.MaskMountID)
	if err != nil || stat.Mask&file.MaskMountID == 0 || stat.MountID != uint64(info.ID) { //nolint:gosec // Mounts only returns positive IDs.
		return file.FilesystemStats{}, false
	}

	stats, err := file.StatFS(dir)
	return stats, err == nil
}

func (s *Sample) setSpace(stats file.FilesystemStats) bool {
	if stats.IsReadOnly() {
		return false
	}

	blockSize := stats.FragmentSize
	if blockSize == 0 {
		blockSize = stats.BlockSize
	}
	if blockSize <= 0 {
		return false
	}
	if stats.AvailableBlocks > stats.FreeBlocks || stats.FreeBlocks > stats.Blocks {
		return false
	}

	bytesPerBlock := uint64(blockSize)
	if stats.Blocks > math.MaxInt64/bytesPerBlock {
		return false
	}

	// The validated capacity bounds all three byte counts.
	s.Capacity = int64(stats.Blocks * bytesPerBlock)                               //nolint:gosec
	s.Available = int64(stats.AvailableBlocks * bytesPerBlock)                     //nolint:gosec
	s.Reserved = int64((stats.FreeBlocks - stats.AvailableBlocks) * bytesPerBlock) //nolint:gosec
	return true
}
