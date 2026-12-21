package opaque

import "github.com/alexfalkowski/go-signal/v2"

// Module wires opaque token verification into [github.com/alexfalkowski/go-signal/v2].
var Module = signal.Module(
	signal.Constructor(NewVerifier),
	signal.Register(registerConfig),
)

// registerConfig triggers token validation at startup even when no consumer requests a [Verifier].
func registerConfig(_ *Config) {
}
