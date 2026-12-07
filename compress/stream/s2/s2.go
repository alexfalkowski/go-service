package s2

import (
	"github.com/alexfalkowski/go-service/v3/compress/stream/io"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/klauspost/compress/s2"
)

// NewCompressor constructs a streaming S2 compressor.
func NewCompressor() *Compressor {
	return &Compressor{}
}

// Compressor implements [github.com/alexfalkowski/go-service/v3/compress/stream.Compressor]
// using S2 frames.
type Compressor struct{}

// Compress writes the S2 framing format, with periodic stream headers.
func (c *Compressor) Compress(ctx context.Context, dst io.Writer, src io.Reader) error {
	return io.EncodeSegments(ctx, src, dst, s2.NewWriter(nil, s2.WriterConcurrency(1)))
}

// Decompress reads the S2 framing format.
func (c *Compressor) Decompress(ctx context.Context, dst io.Writer, src io.Reader) error {
	input := io.NewReader(ctx, src)
	return io.Decode(ctx, input, dst, s2.NewReader(input))
}
