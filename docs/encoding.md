# 🧾 Encoding and compression

[← Back to README](../README.md)

## Encoders

For a single value, request `*encoding.Map` in your constructor. Choose a format that both the producer and consumer support and use its name with `Get(kind)`.

| Payload | Encoder names |
| --- | --- |
| Structured text | `json`, `hjson`, `toml`, `yaml` |
| Protocol Buffers | `protobuf`, `protojson`, `prototext` |
| Binary objects | `msgpack`, `gob` |
| Pass-through for `io.ReaderFrom` and `io.WriterTo` | `bytes` |

For sequences of values, request `*stream.Map` from `encoding/stream`. It supports `json`, `msgpack`, `gob` and `yaml`.

### HTTP content types

For HTTP clients, choose a [media type](transport.md#http-content-types) for the request body and set `Accept` separately for the response.

- Use `application/x-ndjson` for both sides of an [HTTP stream](transport.md#http-streaming-ndjson).
- For a unary YAML request, use `Content-Type: application/yaml`. Sending `application/yml` results in HTTP 415.
- To receive TOML, MessagePack or gob, request that format in `Accept`. Sending any of those formats as a unary request body results in HTTP 415.

## Compression

Choose `none`, `zstd` or `snappy` for subsystems that support compression.

For files or other byte streams, request `*stream.Map` from `compress/stream` in your constructor. For byte slices, request `*compress.Map`. If the format comes from configuration, check that `Get(kind)` found a codec before using it.

For large files, use `Compress(ctx, dst, src)` or `Decompress(ctx, dst, src)` on the streaming codec to bound memory use. Close both streams yourself and discard partial output on error. If cancellation must interrupt blocked I/O, use a reader or writer that supports deadlines or cancellation.

Both APIs use standard Zstandard frames. The streaming decoder reads self-contained `.zst` frames with windows up to 256 MB (256,000,000 bytes). See the [Zstandard frame specification](https://www.rfc-editor.org/rfc/rfc8878.html).

Snappy uses its framing format for streams and its block format for byte slices. The `none` codec copies bytes unchanged.

If you used `s2`, switch to `snappy` or `zstd`. Use an S2-compatible reader to convert any stored S2 blocks or streams you need to keep. Changing the cache compressor starts a fresh key namespace. See [cache configuration](cache.md).
