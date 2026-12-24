// Package ksuid provides KSUID generation and parsing helpers used by go-service.
//
// This package integrates KSUID generation behind the go-service ID abstraction.
// KSUID values are operational identifiers with time-sortable characteristics;
// they are not secret material or bearer tokens.
//
// Set id.kind to ksuid and request [github.com/alexfalkowski/go-service/v3/id.Generator] in your constructor. Use [Parse] to decode a stored ID.
package ksuid
