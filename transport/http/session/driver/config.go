package driver

const defaultMaxEntries = 1024

// Config selects session storage independently of the application cache.
type Config struct {
	// Options supplies the Redis URL source under "url". Use a dedicated database.
	Options map[string]any `yaml:"options,omitempty" json:"options,omitempty" toml:"options,omitempty" validate:"required_if=Kind redis"`

	// Kind selects ttlcache for one process or redis for shared sessions.
	Kind string `yaml:"kind" json:"kind" toml:"kind" validate:"required,oneof=ttlcache redis"`

	// MaxEntries bounds pre-sessions and signed-in sessions together in memory.
	// Pre-sessions can only evict other pre-sessions.
	// Zero uses the default of 1024 entries.
	MaxEntries int `yaml:"max_entries,omitempty" json:"max_entries,omitempty" toml:"max_entries,omitempty" validate:"gte=0"`
}

// IsEnabled reports whether a session store is configured.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// GetMaxEntries returns the in-memory session limit, with a minimum of one.
// A nil receiver or zero limit uses the default.
func (c *Config) GetMaxEntries() int {
	if c == nil || c.MaxEntries == 0 {
		return defaultMaxEntries
	}

	return max(c.MaxEntries, 1)
}
