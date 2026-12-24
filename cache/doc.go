// Package cache provides cache abstractions, configuration, and drivers for go-service.
//
// Set cache.kind to redis or ttlcache. Request a *[Cache] in your constructor or use [Get], [Persist] and [GetOrPersist] with the request context.
//
// Omit the cache block to disable caching. The injected *[Cache] is then nil, [Persist] does nothing and [Get] returns nil, false, nil.
// [GetOrPersist] returns a nil value without calling the loader. Handle this case if your service also runs without a cache.
//
// # Value encoding
//
// [Cache] persists arbitrary values by encoding (and optionally compressing) them before passing them to
// the configured driver. The encoder/compressor used is selected by configuration with sensible defaults.
// The configured encoder and compressor are also included in the driver key namespace so format changes
// create cache misses instead of decoding values written by an incompatible format.
//
// # Redis compatibility
//
// Atomic publication through [Cache.GetOrPersist] and the package-level
// [GetOrPersist] helper requires Redis 7.0-compatible `SET` semantics when the
// built-in Redis driver is selected. The driver publishes with `SET ... NX GET`
// so concurrent writers converge on the stored winner.
//
// # TTL resolution
//
// TTL handling depends on the selected driver. The built-in in-memory "ttlcache"
// driver stores a bounded number of values in process memory, expires entries
// when they are read, and removes expired entries before saving new values.
//
// # Flush behavior
//
// [Cache.Flush] delegates to the selected driver and can have backend-wide
// effects. The built-in Redis backend uses Redis FLUSHDB, so it clears the
// entire selected Redis database, including keys that were not created through
// this cache facade. Use a dedicated Redis database for go-service cache data
// before calling Flush against Redis.
package cache
