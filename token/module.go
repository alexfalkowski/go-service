package token

import (
	"github.com/alexfalkowski/go-service/v3/token/opaque"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module registers validation rules for token configuration.
var Module = signal.Module(
	opaque.Module,
)
