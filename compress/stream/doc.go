// Package stream provides a registry of streaming compression codecs.
//
// Use [NewMap] or obtain a [Map] through [Module], then call [Map.Get] with a
// codec kind. The returned [Compressor] takes a reader and writer per call and
// finalizes its codec state before returning.
//
// Streaming registrations are independent of the byte-slice registry in
// [github.com/alexfalkowski/go-service/v3/compress]. Each streaming codec has
// its own package under compress/stream.
//
// # Stream formats
//
//   - "zstd" uses standard Zstandard frames for both APIs. The stream decoder
//     accepts existing .zst files within its window limit.
//   - "s2" uses the S2 framing format for streams and the S2 block format for byte slices.
//   - "snappy" uses the Snappy framing format for streams and the Snappy block format for byte slices.
//   - "none" copies the input bytes unchanged in both APIs.
package stream
