// Package driver provides cache driver construction and related helpers for go-service.
//
// Set cache.kind to redis or ttlcache. Omit the cache block to disable caching.
//
// For Redis, set cache.options.url to a source such as env:CACHE_URL. The framework resolves the URL and instruments the Redis client.
//
// The built-in "ttlcache" driver uses a bounded in-process cache and expires entries
// when they are read or before new values are saved.
//
// If the configured kind is unknown, [NewDriver] returns
// [github.com/alexfalkowski/go-service/v3/cache/driver/errors.ErrNotFound].
//
// # Flush behavior
//
// [Driver.Flush] is intentionally backend-specific. The built-in ttlcache
// backend clears its in-process entries. The built-in Redis backend calls
// Redis FLUSHDB, which clears the entire selected Redis database, including
// keys not created by go-service cache key namespacing.
//
// # Errors
//
// Package [github.com/alexfalkowski/go-service/v3/cache/driver/errors] provides
// shared sentinel errors and helper functions to classify backend-specific miss
// conditions in a backend-agnostic way.
package driver
