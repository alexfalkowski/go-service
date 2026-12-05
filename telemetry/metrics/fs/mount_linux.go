package fs

import (
	"strconv"
	"unicode/utf8"

	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/prometheus/procfs"
)

var mountPathDecoder = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

type mountSample struct {
	path, device, fsType string
	space
}

func readMounts(fs *os.FS) []mountSample {
	table, err := fs.VFS.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}

	proc, err := procfs.Self()
	if err != nil {
		return nil
	}

	var mounts []mountSample
	observed := make(map[string]bool)
	for line := range strings.SplitSeq(string(table), "\n") {
		mount, ok := readMount(proc, line)
		if ok && !observed[mount.path] {
			mounts = append(mounts, mount)
			observed[mount.path] = true
		}
	}
	return mounts
}

func readMount(proc procfs.Proc, line string) (mountSample, bool) {
	// Only the first separator ends the optional fields. The source itself
	// can be a dash. An unrecognized record does not invalidate its peers.
	left, right, ok := strings.Cut(line, " - ")
	if !ok {
		return mountSample{}, false
	}

	fsType, rest, _ := strings.Cut(right, " ")
	device, _, ok := strings.Cut(rest, " ")
	if !ok || !strings.HasPrefix(device, "/dev/") || strings.HasPrefix(fsType, "fuse") {
		return mountSample{}, false
	}

	fields := slices.Collect(strings.SplitSeq(left, " "))
	if len(fields) < 6 || !slices.Contains(slices.Collect(strings.SplitSeq(fields[5], ",")), "rw") {
		return mountSample{}, false
	}

	path := mountPathDecoder.Replace(fields[4])
	space, ok := readSpace(proc, path, fields[0])
	if !ok {
		return mountSample{}, false
	}

	return mountSample{
		path:   label(path),
		device: label(mountPathDecoder.Replace(device)),
		fsType: label(fsType),
		space:  space,
	}, true
}

// Linux paths may contain arbitrary bytes, while exporters require UTF-8.
// Absolute paths start with a slash, so a quoted path has a distinct label.
func label(value string) string {
	if utf8.ValidString(value) {
		return value
	}
	return strconv.Quote(value)
}
