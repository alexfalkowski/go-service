package zstd

import (
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/compress/stream/io"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/klauspost/compress/zstd"
)

// NewCompressor constructs a streaming Zstandard compressor.
func NewCompressor() *Compressor {
	return &Compressor{}
}

// Compressor implements [github.com/alexfalkowski/go-service/v3/compress/stream.Compressor]
// using standard Zstandard frames.
type Compressor struct{}

// Compress writes a standard Zstandard frame using one codec worker.
func (c *Compressor) Compress(ctx context.Context, dst io.Writer, src io.Reader) error {
	output := io.NewWriter(ctx, dst)
	encoder, err := zstd.NewWriter(output, zstd.WithEncoderConcurrency(1), zstd.WithZeroFrames(true))
	if err != nil {
		return err
	}

	return io.Encode(ctx, src, output, encoder)
}

// Decompress reads standard Zstandard frames using one codec worker.
// The decoder accepts windows up to [bytes.MaxConfigSize].
func (c *Compressor) Decompress(ctx context.Context, dst io.Writer, src io.Reader) error {
	input := io.NewReader(ctx, src)
	decoder, err := zstd.NewReader(input, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(uint64(bytes.MaxConfigSize)))
	if err != nil {
		return err
	}
	defer decoder.Close()

	return io.Decode(ctx, input, dst, decoder)
}
