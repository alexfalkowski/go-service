# 💾 Cache

[← Back to README](../README.md)

Use `cache.Get` and `cache.Persist` with the request context in your service. Choose where to store results under `cache`. Omit the block to disable caching.

## Cache results in one process

Choose `ttlcache` when each replica can keep its own results and start with an empty cache after a restart. Set `max_entries` to limit the number of entries per process. The default is 1,024 entries. Zero selects the default and negative values fail validation.

```yaml
cache:
  kind: ttlcache
  max_entries: 1024
```

## Share results across replicas

Choose `redis` and set `CACHE_URL` to the connection URL for a dedicated Redis database. If you use `GetOrPersist`, choose a backend compatible with [Redis 7.0 or later](https://redis.io/docs/latest/commands/set/).

> [!WARNING]
> Flushing the Redis cache clears the entire selected database. Keep unrelated data in a separate database.

```yaml
cache:
  kind: redis
  compressor: zstd
  encoder: json
  max_size: 4MB
  options:
    url: env:CACHE_URL
```

## Choose a value format and size limit

Set `max_size` to cover your largest encoded value both before and after compression. The same limit applies when reading decompressed values. The default is `4MB`, including when you set it to zero.

Choose an [encoder and compressor](encoding.md) supported by every replica. A missing or unrecognized encoder selects JSON and a missing or unrecognized compressor disables compression. Protobuf messages always use `protobuf`. Streams that implement `io.WriterTo` or `io.ReaderFrom` use `bytes`.

If hits drop after a deployment, compare `encoder` and `compressor` across replicas. Changing either setting starts a new cache namespace, so requests must repopulate it.
