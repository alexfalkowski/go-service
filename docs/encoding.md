# 🧾 Encoding and compression

[← Back to README](../README.md)

## Encoders

Request `*encoding.Map` for single values. Use the canonical name for each encoder when calling `Get(kind)`.

| Payload | Encoder names |
| --- | --- |
| Structured text | `json`, `hjson`, `toml`, `yaml` |
| Protocol Buffers | `protobuf`, `protojson`, `prototext` |
| Binary objects | `msgpack`, `gob` |
| Pass-through for `io.ReaderFrom` and `io.WriterTo` | `bytes` |

For sequences of values, request `*stream.Map` from `encoding/stream`. It supports `json`, `msgpack`, `gob` and `yaml`.

### HTTP content types

[HTTP streaming](transport.md#http-streaming-ndjson) supports only `application/x-ndjson` for requests and responses.

Unary REST and RPC handlers resolve aliases such as `pb`, `proto`, `protobin`, `pbbin`, `pbtxt`, `prototxt`, `pbjson`, `octet-stream` and `plain` before looking up the encoder. Use canonical names when accessing the registry directly.

For unary YAML request bodies, use `Content-Type: application/yaml`. The default handlers reject `application/yml` with HTTP 415.

Unary handlers can send TOML, MessagePack and gob responses. They reject those formats in request bodies with HTTP 415. See [HTTP content types](transport.md#http-content-types) for the accepted media types and negotiation rules.

## Compression

Choose `none`, `zstd` or `snappy` for subsystems that support compression.

For files or other byte streams, request a `*stream.Map` from `compress/stream` in your constructor. Call `Get(kind)` on the injected registry to select a codec. It returns `nil` for an unavailable kind. For byte slices, request a `*compress.Map`.

Call `Compress(ctx, dst, src)` or `Decompress(ctx, dst, src)` on the streaming codec to copy with bounded memory. Both calls leave `src` and `dst` open. Cancellation is checked during copying, and interrupting blocked I/O depends on the reader or writer. An error can leave partial output in `dst`.

Both APIs use standard Zstandard frames. The streaming decoder reads self-contained `.zst` frames with windows up to 256 MB (256,000,000 bytes). See the [Zstandard frame specification](https://www.rfc-editor.org/rfc/rfc8878.html).

Snappy uses its framing format for streams and its block format for byte slices. The `none` codec copies bytes unchanged.

If you used `s2`, switch to `snappy` or `zstd`. Use an S2-compatible reader to convert any stored S2 blocks or streams you need to keep. Changing the cache compressor starts a fresh key namespace. See [cache configuration](cache.md).
