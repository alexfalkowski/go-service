package mvc

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the MVC [Server] and its template [FunctionMap].
var Module = signal.Module(
	signal.Constructor(NewFunctionMap),
	signal.Constructor(NewServer),
)
