// Package xid provides XID generation and parsing helpers used by go-service.
//
// This package integrates XID generation behind the go-service ID abstraction.
//
// Set id.kind to xid and request [github.com/alexfalkowski/go-service/v3/id.Generator] in your constructor. Use [Parse] to decode a stored ID.
package xid
