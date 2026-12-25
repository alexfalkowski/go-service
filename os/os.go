package os

import (
	"os"

	"github.com/alexfalkowski/go-service/v4/runtime"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// ExitCodeSuccess indicates successful process completion.
const ExitCodeSuccess = 0

// ExitCodeFailure indicates a command or application error.
const ExitCodeFailure = 1

// ExitCodeServeFailure indicates an asynchronous server Serve failure.
const ExitCodeServeFailure = 2

// OpenReadOnly aliases [os.O_RDONLY].
const OpenReadOnly = os.O_RDONLY

// OpenWriteOnly aliases [os.O_WRONLY].
const OpenWriteOnly = os.O_WRONLY

// OpenReadWrite aliases [os.O_RDWR].
const OpenReadWrite = os.O_RDWR

// OpenAppend aliases [os.O_APPEND].
const OpenAppend = os.O_APPEND

// OpenCreate aliases [os.O_CREATE].
const OpenCreate = os.O_CREATE

// OpenExclusive aliases [os.O_EXCL].
const OpenExclusive = os.O_EXCL

// OpenSync aliases [os.O_SYNC].
const OpenSync = os.O_SYNC

// OpenTruncate aliases [os.O_TRUNC].
const OpenTruncate = os.O_TRUNC

// Args is the process argument vector used by go-service CLI helpers.
//
// It is initialized from [os.Args] at package init time and is provided so
// go-service code can depend on go-service packages consistently. Tests or
// embedders that need to override arguments after init should assign Args
// directly.
var Args = os.Args

// Stdout is the standard output file descriptor.
//
// It is an alias of [os.Stdout] and is typically used for writing user-facing
// output from CLIs.
var Stdout = os.Stdout

// File is an alias of [os.File].
//
// It represents an open file descriptor and is provided so go-service code can
// depend on go-service packages consistently.
type File = os.File

// PathError aliases [os.PathError], which reports errors from operations on a path.
type PathError = os.PathError

// LinkError aliases [os.LinkError], which records errors from link and rename operations.
type LinkError = os.LinkError

// Root aliases [os.Root] for filesystem operations within a directory tree.
type Root = os.Root

// OpenFile wraps [os.OpenFile] to open a host file with the supplied flags.
// The creation mode perm applies only to new files. The caller must close the returned file.
func OpenFile(name string, flag int, perm FileMode) (*File, error) {
	return os.OpenFile(name, flag, perm)
}

// OpenRoot wraps [os.OpenRoot] to open a directory for rooted filesystem
// operations. The caller must close the returned root.
func OpenRoot(name string) (*Root, error) {
	return os.OpenRoot(name)
}

// OpenInRoot wraps [os.OpenInRoot] to open a file for reading within dir.
func OpenInRoot(dir, name string) (*File, error) {
	return os.OpenInRoot(dir, name)
}

// CreateTemp creates a new temporary file in the directory dir, opens it for
// reading and writing, and returns the resulting *[File].
//
// It forwards to [os.CreateTemp]. If dir is empty, CreateTemp uses the default
// directory for temporary files (see [os.TempDir]).
func CreateTemp(dir, pattern string) (*File, error) {
	return os.CreateTemp(dir, pattern)
}

// Getenv returns the value of the environment variable named by key.
func Getenv(key string) string {
	return os.Getenv(key)
}

// LookupEnv returns the value of the environment variable named by key and whether it is present.
func LookupEnv(key string) (string, bool) {
	return os.LookupEnv(key)
}

// Environ returns a copy of strings representing the environment.
func Environ() []string {
	return os.Environ()
}

// Setenv sets the value of the environment variable named by key to value.
func Setenv(key, value string) error {
	return os.Setenv(key, value)
}

// Unsetenv unsets the environment variable named by key.
func Unsetenv(key string) error {
	return os.Unsetenv(key)
}

// Exit causes the current program to exit with the given status code.
//
// This forwards to [os.Exit]. Note that deferred functions are not run.
func Exit(code int) {
	os.Exit(code)
}

// Executable returns the absolute path of the running program's executable.
//
// It forwards to [os.Executable] and panics if the executable path cannot be
// determined (via [runtime.Must]).
//
// Use this helper when inability to determine the executable is considered
// unrecoverable for your service. If you need to handle the error, call
// [os.Executable] directly.
func Executable() string {
	path, err := os.Executable()
	runtime.Must(err)

	return path
}

// UserHomeDir returns the current user's home directory.
//
// It forwards to [os.UserHomeDir] and panics if the home directory cannot be
// determined (via [runtime.Must]).
//
// Use this helper when inability to determine the home directory is considered
// unrecoverable for your service. If you need to handle the error, call
// [os.UserHomeDir] directly.
func UserHomeDir() string {
	dir, err := os.UserHomeDir()
	runtime.Must(err)

	return dir
}

// UserConfigDir returns the default root directory to use for user-specific
// configuration data.
//
// It forwards to [os.UserConfigDir] and panics if the configuration directory
// cannot be determined (via [runtime.Must]).
//
// Use this helper when inability to determine the config directory is considered
// unrecoverable for your service. If you need to handle the error, call
// [os.UserConfigDir] directly.
func UserConfigDir() string {
	dir, err := os.UserConfigDir()
	runtime.Must(err)

	return dir
}

// SanitizeArgs removes Go test runner flags from args.
//
// When tests execute a package as a binary, the go test harness injects flags of
// the form "-test.*" (for example "-test.v"). If you reuse an argv slice (for
// example passing it through to another command parser), those flags can be
// surprising and may break flag parsing.
//
// SanitizeArgs returns a copy of args with any injected go test runner flag of
// the form "-test.*" removed. Relative ordering of the remaining arguments is
// preserved.
func SanitizeArgs(args []string) []string {
	return slices.DeleteFunc(slices.Clone(args), func(s string) bool { return strings.HasPrefix(s, "-test.") })
}
