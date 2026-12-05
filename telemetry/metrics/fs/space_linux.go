package fs

import (
	"math"
	"strconv"

	"github.com/prometheus/procfs"
	"golang.org/x/sys/unix"
)

type space struct {
	capacity int64
	free     int64
	reserved int64
}

func readSpace(proc procfs.Proc, path, mountID string) (space, bool) {
	fd, err := unix.Open(path, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return space{}, false
	}
	defer unix.Close(fd)

	// A mount can disappear after discovery. Check the opened directory's mount ID
	// so we do not report the underlying filesystem under the removed mount.
	descriptorInfo, err := proc.FDInfo(strconv.Itoa(fd))
	if err != nil || descriptorInfo.MntID != mountID {
		return space{}, false
	}

	var stats unix.Statfs_t
	if err := unix.Fstatfs(fd, &stats); err != nil || stats.Flags&unix.ST_RDONLY != 0 {
		return space{}, false
	}

	return spaceFromFilesystemStats(stats)
}

func spaceFromFilesystemStats(stats unix.Statfs_t) (space, bool) {
	blockSize := stats.Frsize
	if blockSize == 0 {
		blockSize = stats.Bsize
	}
	if blockSize <= 0 {
		return space{}, false
	}
	if stats.Bavail > stats.Bfree || stats.Bfree > stats.Blocks {
		return space{}, false
	}

	bytesPerBlock := uint64(blockSize)
	if stats.Blocks > math.MaxInt64/bytesPerBlock {
		return space{}, false
	}

	bytesFromBlocks := func(blocks uint64) int64 {
		return int64(blocks * bytesPerBlock) //nolint:gosec // The validated capacity bounds every block count and byte count.
	}
	return space{
		capacity: bytesFromBlocks(stats.Blocks),
		free:     bytesFromBlocks(stats.Bavail),
		reserved: bytesFromBlocks(stats.Bfree - stats.Bavail),
	}, true
}
