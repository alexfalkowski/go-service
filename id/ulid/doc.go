// Package ulid provides ULID generation and parsing helpers used by go-service.
//
// This package integrates ULID generation behind the go-service ID abstraction.
// ULID values are operational identifiers with time-sortable characteristics;
// they are not secret material or bearer tokens.
//
// Set id.kind to ulid and request [github.com/alexfalkowski/go-service/v3/id.Generator] in your constructor. Use [Parse] to decode a stored ID.
package ulid
