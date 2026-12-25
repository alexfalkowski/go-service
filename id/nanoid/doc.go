// Package nanoid provides NanoID-based ID generation helpers used by go-service.
//
// This package integrates NanoID generation behind the go-service ID abstraction.
// NanoID values produced here are operational identifiers, not secret material
// or bearer tokens.
//
// Set id.kind to nanoid and request [github.com/alexfalkowski/go-service/v4/id.Generator] in your constructor.
package nanoid
