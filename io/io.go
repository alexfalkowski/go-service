package io

import (
	"bytes"
	"io"
)

// EOF aliases [io.EOF].
var EOF = io.EOF

// ErrUnexpectedEOF aliases [io.ErrUnexpectedEOF].
var ErrUnexpectedEOF = io.ErrUnexpectedEOF

// ErrClosedPipe aliases [io.ErrClosedPipe].
var ErrClosedPipe = io.ErrClosedPipe

// ErrNoProgress aliases [io.ErrNoProgress].
var ErrNoProgress = io.ErrNoProgress

// ErrShortBuffer aliases [io.ErrShortBuffer].
var ErrShortBuffer = io.ErrShortBuffer

// ErrShortWrite aliases [io.ErrShortWrite].
var ErrShortWrite = io.ErrShortWrite

// Discard aliases [io.Discard].
var Discard = io.Discard

// SeekStart aliases [io.SeekStart].
const SeekStart = io.SeekStart

// SeekCurrent aliases [io.SeekCurrent].
const SeekCurrent = io.SeekCurrent

// SeekEnd aliases [io.SeekEnd].
const SeekEnd = io.SeekEnd

// ByteReader aliases [io.ByteReader].
type ByteReader = io.ByteReader

// ByteScanner aliases [io.ByteScanner].
type ByteScanner = io.ByteScanner

// ByteWriter aliases [io.ByteWriter].
type ByteWriter = io.ByteWriter

// Closer aliases [io.Closer].
type Closer = io.Closer

// Reader is an alias for [io.Reader].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type Reader = io.Reader

// ReaderAt aliases [io.ReaderAt].
type ReaderAt = io.ReaderAt

// ReaderFrom is an alias for [io.ReaderFrom].
//
// It is provided so go-service code can depend on a consistent import path while
// preserving standard library semantics.
type ReaderFrom = io.ReaderFrom

// ReadCloser is an alias for [io.ReadCloser].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type ReadCloser = io.ReadCloser

// ReadSeeker aliases [io.ReadSeeker].
type ReadSeeker = io.ReadSeeker

// ReadSeekCloser aliases [io.ReadSeekCloser].
type ReadSeekCloser = io.ReadSeekCloser

// ReadWriter aliases [io.ReadWriter].
type ReadWriter = io.ReadWriter

// ReadWriteCloser aliases [io.ReadWriteCloser].
type ReadWriteCloser = io.ReadWriteCloser

// ReadWriteSeeker aliases [io.ReadWriteSeeker].
type ReadWriteSeeker = io.ReadWriteSeeker

// RuneReader aliases [io.RuneReader].
type RuneReader = io.RuneReader

// RuneScanner aliases [io.RuneScanner].
type RuneScanner = io.RuneScanner

// Seeker aliases [io.Seeker].
type Seeker = io.Seeker

// StringWriter aliases [io.StringWriter].
type StringWriter = io.StringWriter

// Writer is an alias for [io.Writer].
//
// It is provided so go-service code can depend on a consistent import path while
// preserving standard library semantics.
type Writer = io.Writer

// WriterAt aliases [io.WriterAt].
type WriterAt = io.WriterAt

// WriterTo is an alias for [io.WriterTo].
//
// It is provided so go-service code can depend on a consistent import path while
// preserving standard library semantics.
type WriterTo = io.WriterTo

// WriteCloser aliases [io.WriteCloser].
type WriteCloser = io.WriteCloser

// WriteSeeker aliases [io.WriteSeeker].
type WriteSeeker = io.WriteSeeker

// Resetter is implemented by values that can reset themselves to an empty state.
//
// It is useful for generic code that wants to repopulate reusable buffers or
// readers without appending to their previous contents.
type Resetter interface {
	Reset()
}

// NopCloser returns a ReadCloser with a no-op Close method wrapping r.
//
// This is a thin wrapper around [io.NopCloser].
func NopCloser(r Reader) ReadCloser {
	return io.NopCloser(r)
}

// PipeReader is an alias for [io.PipeReader].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type PipeReader = io.PipeReader

// PipeWriter is an alias for [io.PipeWriter].
//
// It is provided so go-service code can depend on a consistent import path while preserving
// standard library semantics.
type PipeWriter = io.PipeWriter

// Pipe creates a synchronous in-memory pipe connecting a [PipeReader] and a [PipeWriter].
//
// This is a thin wrapper around [io.Pipe].
func Pipe() (*PipeReader, *PipeWriter) {
	return io.Pipe()
}

// LimitReader returns a [Reader] that reads from r but stops with [EOF] after n bytes.
//
// This is a thin wrapper around [io.LimitReader].
func LimitReader(r Reader, n int64) Reader {
	return io.LimitReader(r, n)
}

// LimitedReader aliases [io.LimitedReader].
type LimitedReader = io.LimitedReader

// NewSectionReader wraps [io.NewSectionReader].
func NewSectionReader(r ReaderAt, off, n int64) *SectionReader {
	return io.NewSectionReader(r, off, n)
}

// SectionReader aliases [io.SectionReader].
type SectionReader = io.SectionReader

// NewOffsetWriter wraps [io.NewOffsetWriter].
func NewOffsetWriter(w WriterAt, off int64) *OffsetWriter {
	return io.NewOffsetWriter(w, off)
}

// OffsetWriter aliases [io.OffsetWriter].
type OffsetWriter = io.OffsetWriter

// MultiReader wraps [io.MultiReader] to read from its readers in order.
func MultiReader(readers ...Reader) Reader {
	return io.MultiReader(readers...)
}

// MultiWriter wraps [io.MultiWriter] to write to destinations in order, stopping on the first error.
func MultiWriter(writers ...Writer) Writer {
	return io.MultiWriter(writers...)
}

// TeeReader wraps [io.TeeReader] to copy data read from r to w.
func TeeReader(r Reader, w Writer) Reader {
	return io.TeeReader(r, w)
}

// Copy copies from src to dst until either [EOF] is reached on src or an error occurs.
//
// This is a thin wrapper around [io.Copy].
func Copy(dst Writer, src Reader) (int64, error) {
	return io.Copy(dst, src)
}

// CopyBuffer wraps [io.CopyBuffer].
func CopyBuffer(dst Writer, src Reader, buf []byte) (int64, error) {
	return io.CopyBuffer(dst, src, buf)
}

// CopyN wraps [io.CopyN].
func CopyN(dst Writer, src Reader, n int64) (int64, error) {
	return io.CopyN(dst, src, n)
}

// ReadAtLeast wraps [io.ReadAtLeast].
func ReadAtLeast(r Reader, buf []byte, minimum int) (int, error) {
	return io.ReadAtLeast(r, buf, minimum)
}

// ReadFull reads exactly len(buf) bytes from r into buf.
//
// This is a thin wrapper around [io.ReadFull].
func ReadFull(r Reader, buf []byte) (int, error) {
	return io.ReadFull(r, buf)
}

// WriteString writes the contents of s to w.
//
// This is a thin wrapper around [io.WriteString].
func WriteString(w Writer, s string) (int, error) {
	return io.WriteString(w, s)
}

// ReadAll reads all remaining bytes from r and returns:
//
//   - the captured bytes, and
//   - a fresh [ReadCloser] that reads from those captured bytes.
//
// This is useful when you need to consume a stream but also need to re-read the same content later
// (for example for logging, retries, signatures, or decoding twice).
//
// Memory note: ReadAll loads the entire stream into memory. It should only be used when the input
// size is bounded or otherwise acceptable for buffering.
//
// Error behavior follows [io.ReadAll]: if the read fails, the returned byte slice contains the data
// read before the error, and the returned ReadCloser replays that same partial data. Callers should
// check err before treating the buffered content as complete.
//
// ReadAll does not close r. The returned ReadCloser is independent of the original reader; closing it
// does not affect r.
func ReadAll(r Reader) ([]byte, ReadCloser, error) {
	data, err := io.ReadAll(r)
	return data, NopCloser(bytes.NewReader(data)), err
}
