package token

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the HTTP [Generator] and [Verifier] backed by the shared [Token].
var Module = signal.Module(
	signal.Constructor(NewGenerator),
	signal.Constructor(NewVerifier),
)
