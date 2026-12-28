package user

import "github.com/alexfalkowski/go-signal/v2"

// Module provides a [Verifier] for the local accounts resolved at startup.
var Module = signal.Module(
	signal.Constructor(NewVerifier),
)
