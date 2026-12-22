package metrics

import "github.com/alexfalkowski/go-signal/v2"

// Module registers the HTTP metrics endpoint when Prometheus is enabled.
var Module = signal.Module(
	signal.Register(Register),
)
