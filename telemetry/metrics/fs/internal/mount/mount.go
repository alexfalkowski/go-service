package mount

import "github.com/alexfalkowski/go-service/v4/context"

// Sampler collects filesystem usage for writable mounts.
type Sampler interface {
	// Sample returns the latest readings. Concurrent callers can share a
	// sampler and must treat the returned slice as read-only.
	Sample(ctx context.Context) []Sample
}

// Sample describes one writable mount with UTF-8 labels and space in bytes.
type Sample struct {
	// MountPoint is the directory where the filesystem is mounted.
	MountPoint string
	// Device is the mount source.
	Device string
	// FSType is the filesystem type.
	FSType string
	// Capacity is the total size of the filesystem in bytes.
	Capacity int64
	// Available is the number of bytes available to an unprivileged process.
	Available int64
	// Reserved is the number of free bytes reserved for privileged use.
	Reserved int64
}
