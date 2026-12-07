package io

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
)

// Reader aliases [io.Reader] for streaming codec inputs.
type Reader = io.Reader

// Writer aliases [io.Writer] for streaming codec outputs.
type Writer = io.Writer

// WriteCloser aliases [io.WriteCloser] for streaming encoders.
type WriteCloser = io.WriteCloser

// SourceReader retains read failures from a streaming codec's input.
type SourceReader interface {
	Reader

	// Err returns the first read error other than bare EOF, including cancellation
	// observed by Read. Call Err after reading has stopped.
	Err() error
}

// NewReader wraps src to check for cancellation and preserve read failures.
func NewReader(ctx context.Context, src Reader) SourceReader {
	return &reader{ctx: ctx, src: src}
}

type reader struct {
	ctx context.Context
	src Reader
	err error
}

// Read reads from src when the context is active and no prior read has failed.
func (r *reader) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	if r.err = r.ctx.Err(); r.err != nil {
		return 0, r.err
	}

	n, err := r.src.Read(p)
	if err != nil && err != io.EOF { //nolint:errorlint // EOF joined with a source failure must be preserved.
		r.err = err
	}
	return n, err
}

// Err returns the first error other than bare EOF observed by Read.
func (r *reader) Err() error {
	return r.err
}

// DestinationWriter retains write failures from a streaming codec's output.
type DestinationWriter interface {
	Writer

	// Err returns the first write error, including short writes and cancellation
	// observed by Write. Call Err after writing has stopped.
	Err() error
}

// NewWriter wraps dst to check for cancellation and preserve write failures.
func NewWriter(ctx context.Context, dst Writer) DestinationWriter {
	return &writer{ctx: ctx, dst: dst}
}

type writer struct {
	ctx context.Context
	dst Writer
	err error
}

// Write writes to dst when the context is active and reports short writes.
func (w *writer) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if w.err = w.ctx.Err(); w.err != nil {
		return 0, w.err
	}

	n, err := w.dst.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	w.err = err
	return n, err
}

// Err returns the first error observed by Write.
func (w *writer) Err() error { return w.err }

// Copy copies src to dst with cancellation checks and a fixed-size copy buffer.
func Copy(ctx context.Context, src Reader, dst Writer) error {
	// Wrap both streams so io.Copy cannot bypass the checks or buffer.
	input := NewReader(ctx, src)
	_, err := io.Copy(NewWriter(ctx, dst), input)
	return join(err, input.Err(), ctx.Err())
}

// Encode copies src to encoder and closes it to finalize the stream. Construct
// encoder with dst from [NewWriter]. Close must finish all writes to dst.
func Encode(ctx context.Context, src Reader, dst DestinationWriter, encoder WriteCloser) error {
	err := Copy(ctx, src, encoder)
	closeErr := encoder.Close()
	return join(err, closeErr, dst.Err(), ctx.Err())
}

// ResettableWriteCloser writes and finalizes a stream and can be reused for
// another stream after Close.
type ResettableWriteCloser interface {
	WriteCloser

	// Reset prepares the writer to write a new stream to dst.
	Reset(dst Writer)
}

// EncodeSegments writes src to dst in separately encoded segments. It resets
// and closes encoder for each segment, so the format must support concatenated
// streams. This bounds the block-offset index kept by S2 and Snappy writers.
func EncodeSegments(ctx context.Context, src Reader, dst Writer, encoder ResettableWriteCloser) error {
	const segmentSize = 64 << 20
	output := NewWriter(ctx, dst)
	for {
		encoder.Reset(output)
		segment := io.LimitedReader{R: src, N: segmentSize}
		if err := Encode(ctx, &segment, output, encoder); err != nil || segment.N > 0 {
			return err
		}
	}
}

// Decode copies decoded data to dst and preserves source errors. Use [NewReader]
// with ctx to wrap the original input as src, then construct decoder from src.
// The decoder must read src synchronously so that all source reads have stopped
// when copying ends, including after a destination failure or cancellation.
func Decode(ctx context.Context, src SourceReader, dst Writer, decoder Reader) error {
	err := Copy(ctx, decoder, dst)
	return join(err, src.Err())
}

func join(err error, others ...error) error {
	for _, other := range others {
		if err == nil {
			err = other
		} else if other != nil && !errors.Is(err, other) {
			err = errors.Join(err, other)
		}
	}
	return err
}
