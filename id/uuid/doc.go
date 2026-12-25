// Package uuid provides UUID generation and parsing helpers used by go-service.
//
// This package integrates UUID generation behind the go-service ID abstraction, using the
// standard library's uuid package. UUID values produced here are operational identifiers,
// not secret material or bearer tokens.
//
// Set id.kind to uuid and request [github.com/alexfalkowski/go-service/v4/id.Generator] in your constructor. Use [Parse] to decode a stored ID.
package uuid
