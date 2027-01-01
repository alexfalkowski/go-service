package user

import "github.com/alexfalkowski/go-signal/v2"

// Module shares one [Provider] between the [Verifier] and the session manager.
var Module = signal.Module(
	signal.Constructor(NewProvider, NewVerifier),
	signal.BeforeRegister(registerProvider),
)

// registerProvider forces account loading before any server constructor binds a listener.
func registerProvider(_ Provider) {}
