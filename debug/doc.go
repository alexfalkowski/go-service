// Package debug exposes diagnostic and profiling endpoints on a separate HTTP listener.
//
// With [github.com/alexfalkowski/go-service/v3/module.Server], add a debug block to enable the server. Omit it to disable all debug endpoints.
// Endpoints use the service name as a prefix, for example /my-service/debug/pprof/.
//
// The default address is tcp://:6060. Set debug.address explicitly and restrict network access to trusted operators.
// Configure debug.tls.cert and debug.tls.key for HTTPS. Set debug.tls.ca to require client certificates.
package debug
