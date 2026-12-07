package snappy

import (
	"github.com/alexfalkowski/go-service/v3/compress/stream/io"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/klauspost/compress/snappy"
)

// NewCompressor constructs a streaming Snappy compressor.
func NewCompressor() *Compressor {
	return &Compressor{}
}

// Compressor implements [github.com/alexfalkowski/go-service/v3/compress/stream.Compressor]
// using Snappy frames.
type Compressor struct{}

// Compress writes the Snappy framing format, with periodic stream headers.
func (c *Compressor) Compress(ctx context.Context, dst io.Writer, src io.Reader) error {
	return io.EncodeSegments(ctx, src, dst, snappy.NewBufferedWriter(nil))
}

// Decompress reads the Snappy framing format.
func (c *Compressor) Decompress(ctx context.Context, dst io.Writer, src io.Reader) error {
	input := io.NewReader(ctx, src)
	return io.Decode(ctx, input, dst, snappy.NewReader(input))
}
