package opaque

import "github.com/alexfalkowski/go-signal/v2"

// Module registers the opaque token registry validation rule.
var Module = signal.Module(
	signal.Constructor(newValidation),
)
