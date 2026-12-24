// Package config provides configuration decoding, validation, and DI wiring for go-service.
//
// This package exposes a [Decoder] abstraction. [NewDecoder] selects its source from the "-config" / "-c" flag
// (see `flag.FlagSet.GetConfig`).
//
// # Config routing (-config / -c flag)
//
// [NewDecoder] dispatches based on the value of "-config" / "-c":
//
//   - "file:<path>": loads configuration from the file at <path>. The decoder chooses the parser based
//     on the file extension.
//   - "env:<ENV_VAR>": loads configuration from the environment variable named <ENV_VAR>. The variable
//     value must be formatted as "<extension>:<base64-content>" (for example "yaml:...").
//   - unprefixed values use the default lookup, searching for "<serviceName>.{yaml,hjson,toml,json}" in common
//     locations (executable directory, user config dir, and /etc).
//   - unsupported explicit "kind:location" values fail with [ErrInvalidSource].
//
// Default lookup intentionally requires a valid user configuration directory environment before lookup starts.
// It may resolve the user config directory before probing file candidates, so runtimes using default lookup
// should provide HOME or XDG_CONFIG_HOME. Services that do not want that environment contract should pass an
// explicit source with "file:<path>" or "env:<ENV_VAR>".
//
// # Decoding and validation
//
// For typed configuration, use `NewConfig[T]`, which:
//   - decodes into a newly allocated `*T` using a [Decoder],
//   - rejects empty decoded values by returning [ErrInvalidConfig], and
//   - validates the decoded value using [github.com/alexfalkowski/go-service/v3/config/validate.Validator]
//     (go-playground/validator).
//
// # Application configuration
//
// [github.com/alexfalkowski/go-service/v3/module.Server] and [github.com/alexfalkowski/go-service/v3/module.Client] decode and validate the standard [Config] at startup.
// Request the configuration your component needs in its constructor.
//
// For application-specific settings, embed *[Config] in your service configuration type and register [NewConfig] for that type in your service module.
// Use [github.com/alexfalkowski/go-signal/v2.Decorate] to return the embedded configuration to the framework.
// Provide your own settings from the same decoded value so the service reads its configuration once.
package config
