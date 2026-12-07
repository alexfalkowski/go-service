package stream

import (
	"github.com/alexfalkowski/go-service/v3/compress/stream/io"
	"github.com/alexfalkowski/go-service/v3/context"
)

// Compressor compresses and decompresses streams with memory bounded
// independently of the total stream size. Callers enforce any total input or
// output limit separately.
//
// Both methods leave src and dst open and check ctx during copying. Interrupting
// a blocked read or write depends on the caller's reader or writer. An error can
// leave partial output in dst.
type Compressor interface {
	// Compress writes the compressed representation of src to dst.
	Compress(ctx context.Context, dst io.Writer, src io.Reader) error

	// Decompress writes the decoded representation of src to dst.
	Decompress(ctx context.Context, dst io.Writer, src io.Reader) error
}
