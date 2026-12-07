// Package zstd compresses and decompresses streams in the standard Zstandard
// frame format. The decoder caps its window at
// [github.com/alexfalkowski/go-service/v3/bytes.MaxConfigSize] and supports
// streams whose total decoded size exceeds that limit. [Compressor.Compress]
// writes a frame for empty input, while the byte-slice compressor returns zero bytes.
package zstd
