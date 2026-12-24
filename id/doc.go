// Package id generates operational identifiers for go-service applications.
//
// Request a [Generator] in your constructor and call [Generator.Generate] when you need an ID.
// Set id.kind to uuid, ksuid, ulid, nanoid or xid. Omit the id block to use uuid. Empty or unknown kinds return [ErrNotFound].
//
// Use [uuid.Parse], [ksuid.Parse], [ulid.Parse], or [xid.Parse] to parse ID text.
// NanoIDs are plain strings.
//
// Generator kinds are selected for different operational properties. The "uuid" generator is the
// default and is optimized for the request metadata hot path. The "xid" generator is intentionally
// available for compact, roughly sortable identifiers, but callers should not treat XIDs as opaque
// or unpredictable values.
//
// These generators are for operational identifiers such as request IDs, webhook IDs, and token jti
// values. They are not a secret-material API and should not be used as passwords, bearer tokens, or
// other credentials.
package id
