// Package compress provides compression abstractions and DI wiring for go-service.
//
// This package defines a small interface ([Compressor]) for compressing and
// decompressing `[]byte` payloads, plus a registry ([Map]) used to select an
// implementation by kind at runtime. For compression between readers and
// writers, see [github.com/alexfalkowski/go-service/v4/compress/stream].
//
// The size passed to [Compressor.Compress] limits the uncompressed input. The
// size passed to [Compressor.Decompress] limits the decompressed output. When a
// size limit is exceeded, implementations return
// [github.com/alexfalkowski/go-service/v4/compress/errors.ErrTooLarge].
//
// Request a *[Map] in your constructor. Use [Map.Get] with "zstd", "snappy" or "none" to select a compressor.
// An unknown kind returns nil. Choose "none" explicitly if you want to pass the data through unchanged.
package compress
