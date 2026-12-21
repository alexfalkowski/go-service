package hmac

import "github.com/alexfalkowski/go-service/v3/os"

// Config configures HMAC key material loading for the HMAC-SHA-512 signer wired by this package.
type Config struct {
	// Key is a "source string" that resolves to the raw HMAC key bytes.
	//
	// It supports the go-service source string pattern implemented by [os.FS.ReadSource]:
	//   - "env:NAME" to read from an environment variable,
	//   - "file:/path/to/key" to read from a file, or
	//   - any other value treated as a literal.
	//
	// The signer uses the resolved bytes verbatim. Supply at least [MinKeySize] bytes
	// of high-entropy key material and keep it private.
	Key string `yaml:"key,omitempty" json:"key,omitempty" toml:"key,omitempty"`
}

// IsEnabled reports whether HMAC configuration is enabled.
//
// By convention, a nil *[Config] is treated as "HMAC disabled" by wiring that depends on this configuration.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// GetKey resolves and returns the HMAC key bytes using the configured Key source.
//
// It delegates to [os.FS.ReadSource] with [Config.Key] and returns any read/resolve error from that operation.
func (c *Config) GetKey(fs *os.FS) ([]byte, error) {
	return fs.ReadSource(c.Key)
}
