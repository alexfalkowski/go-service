package http

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the [Router] and its shared [ServeMux] and [RoutePolicy].
var Module = signal.Module(
	signal.Constructor(NewServeMux),
	signal.Constructor(NewRoutePolicy),
	signal.Constructor(NewRouter),
)
