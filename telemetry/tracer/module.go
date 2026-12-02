package tracer

import "github.com/alexfalkowski/go-signal/v2"

// Module wires tracer registration into [github.com/alexfalkowski/go-signal/v2].
//
// It installs the global tracer provider during [signal.BeforeRegister] so the
// configured exporter starts before hooks added by [signal.Register] emit spans.
var Module = signal.Module(
	signal.BeforeRegister(Register),
)
