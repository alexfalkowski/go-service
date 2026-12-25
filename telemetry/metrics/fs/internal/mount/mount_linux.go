//go:build linux && (amd64 || arm64)

package mount

import (
	"strconv"
	"unicode/utf8"

	"github.com/alexfalkowski/go-linux/v7/file"
	"github.com/alexfalkowski/go-linux/v7/procfs"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// ReadSamples reads space usage for writable directories that still match
// the mount IDs recorded during discovery.
func ReadSamples(mounts []procfs.MountInfo) []Sample {
	// file.Open needs a live descriptor even for absolute paths. A path-only
	// handle lets services traverse / without permission to list it.
	root, err := os.OpenFile("/", int(file.Path|file.Directory), 0)
	if err != nil {
		return nil
	}
	defer root.Close()

	return Scan(mounts, func(info procfs.MountInfo) (file.FilesystemStats, bool) {
		return readSpace(root, info)
	})
}

// Scan reports one sample per writable disk mount. The reader returns false
// when it cannot verify the mount's identity or read its statistics.
func Scan(mounts []procfs.MountInfo, read func(procfs.MountInfo) (file.FilesystemStats, bool)) []Sample {
	var samples []Sample
	observed := make(map[string]bool)
	for _, info := range mounts {
		if !writableDisk(info) || observed[info.MountPoint] {
			continue
		}

		stats, ok := read(info)
		var sample Sample
		if !ok || !sample.setSpace(stats) {
			continue
		}

		sample.MountPoint = label(info.MountPoint)
		sample.Device = label(info.Source)
		sample.FSType = label(info.Filesystem)
		samples = append(samples, sample)
		observed[info.MountPoint] = true
	}
	return samples
}

func readMounts() []Sample {
	fs, err := procfs.Open("/proc")
	if err != nil {
		return nil
	}

	proc, err := fs.Self()
	if err != nil {
		return nil
	}

	mounts, err := proc.Mounts()
	if err != nil {
		return nil
	}

	return ReadSamples(mounts)
}

func writableDisk(info procfs.MountInfo) bool {
	_, writable := info.Options["rw"]
	return writable && strings.HasPrefix(info.Source, "/dev/") && !strings.HasPrefix(info.Filesystem, "fuse")
}

// Linux paths may contain arbitrary bytes, while exporters require UTF-8.
// Absolute paths start with a slash, so a quoted path has a distinct label.
func label(value string) string {
	if utf8.ValidString(value) {
		return value
	}
	return strconv.Quote(value)
}
