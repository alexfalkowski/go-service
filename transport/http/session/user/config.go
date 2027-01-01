package user

// Config selects the source of local MVC accounts.
type Config struct {
	// Kind selects the htpasswd format.
	Kind string `yaml:"kind" json:"kind" toml:"kind" validate:"required,oneof=htpasswd"`

	// Source references the complete account list via file:<path> or env:<name>.
	Source string `yaml:"source" json:"source" toml:"source" validate:"required,startswith=file:|startswith=env:"`
}

// IsEnabled reports whether a local account source is configured.
func (c *Config) IsEnabled() bool {
	return c != nil
}
