package rest

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the [Server] for unary and streaming REST routes.
var Module = signal.Module(
	signal.Constructor(NewServer),
)
