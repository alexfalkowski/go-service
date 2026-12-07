package none

import (
	"github.com/alexfalkowski/go-service/v3/compress/stream/io"
	"github.com/alexfalkowski/go-service/v3/context"
)

// NewCompressor constructs a streaming codec that copies bytes directly.
func NewCompressor() *Compressor {
	return &Compressor{}
}

// Compressor implements [github.com/alexfalkowski/go-service/v3/compress/stream.Compressor]
// by copying input unchanged.
type Compressor struct{}

// Compress copies src to dst unchanged.
func (c *Compressor) Compress(ctx context.Context, dst io.Writer, src io.Reader) error {
	return io.Copy(ctx, src, dst)
}

// Decompress copies src to dst unchanged.
func (c *Compressor) Decompress(ctx context.Context, dst io.Writer, src io.Reader) error {
	return io.Copy(ctx, src, dst)
}
