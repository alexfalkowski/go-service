package stream_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/compress/stream"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/klauspost/compress/s2"
	"github.com/klauspost/compress/snappy"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
)

func TestStreamRoundTripsData(t *testing.T) {
	compressors := stream.NewMap()
	for _, kind := range compressorKinds {
		t.Run(kind, func(t *testing.T) {
			codec := compressors.Get(kind)
			for _, tc := range []struct {
				name string
				data string
			}{
				{name: "empty"},
				{name: "multiple blocks", data: strings.Repeat("DuckDB snapshot data\n", 100_000)},
			} {
				t.Run(tc.name, func(t *testing.T) {
					src := &streamReader{reader: strings.NewReader(tc.data)}
					var encoded, decoded streamBuffer
					require.NoError(t, codec.Compress(t.Context(), &encoded, src))
					require.False(t, src.closed, "compression closed the source")
					require.False(t, encoded.closed, "compression closed the destination")
					if kind == "none" {
						require.Equal(t, tc.data, encoded.data.String())
					}

					src = &streamReader{reader: &encoded.data}
					require.NoError(t, codec.Decompress(t.Context(), &decoded, src))
					require.Equal(t, tc.data, decoded.data.String())
					require.False(t, src.closed, "decompression closed the source")
					require.False(t, decoded.closed, "decompression closed the destination")
				})
			}
		})
	}
}

func TestStreamRoundTripsLargeInputs(t *testing.T) {
	compressors := stream.NewMap()
	for _, tc := range []struct {
		kind string
		size int64
	}{
		{kind: "s2", size: 128<<20 + 1},
		{kind: "snappy", size: 128<<20 + 1},
		{kind: "zstd", size: 1<<30 + 1},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			codec := compressors.Get(tc.kind)
			var encoded bytes.Buffer
			require.NoError(t, codec.Compress(t.Context(), &encoded, io.LimitReader(zeroReader{}, tc.size)))

			var decoded zeroCounter
			require.NoError(t, codec.Decompress(t.Context(), &decoded, &encoded))
			require.Equal(t, tc.size, decoded.size)
		})
	}
}

func TestStreamCancellation(t *testing.T) {
	compressors := stream.NewMap()
	t.Run("zstd skippable frame", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		// A skippable frame carries two bytes of metadata. Cancel after reading the first.
		header := []byte{0x50, 0x2a, 0x4d, 0x18, 2, 0, 0, 0}
		src := io.MultiReader(
			bytes.NewReader(header),
			io.TeeReader(strings.NewReader("a"), &cancelWriter{cancel: cancel}),
			strings.NewReader("b"),
		)
		err := compressors.Get("zstd").Decompress(ctx, io.Discard, src)
		require.ErrorIs(t, err, context.Canceled)
	})

	for _, kind := range compressorKinds {
		t.Run(kind, func(t *testing.T) {
			codec := compressors.Get(kind)
			data := strings.Repeat("snapshot", 1<<18)
			var encoded bytes.Buffer
			require.NoError(t, codec.Compress(t.Context(), &encoded, strings.NewReader(data)))

			for _, tc := range []struct {
				name string
				run  func(context.Context, io.Writer, io.Reader) error
				data string
			}{
				{name: "compress", run: codec.Compress, data: data},
				{name: "decompress", run: codec.Decompress, data: encoded.String()},
			} {
				t.Run(tc.name, func(t *testing.T) {
					ctx, cancel := context.WithCancel(t.Context())
					cancel()
					src := &test.TrackingReader{Err: test.ErrFailed}
					require.ErrorIs(t, tc.run(ctx, test.ErrWriter{}, src), context.Canceled)
					require.Zero(t, src.Reads, "a pre-canceled operation read from the source")

					ctx, cancel = context.WithCancel(t.Context())
					defer cancel()
					dst := &cancelWriter{cancel: cancel}
					require.ErrorIs(t, tc.run(ctx, dst, strings.NewReader(tc.data)), context.Canceled)
					require.Positive(t, dst.writes, "cancellation occurred after output began")

					t.Run("interrupted pipe write", func(t *testing.T) {
						ctx, cancel := context.WithCancel(t.Context())
						defer cancel()
						r, w := io.Pipe()
						defer w.Close()
						stop := context.AfterFunc(ctx, func() {
							_ = r.Close()
						})
						defer stop()

						dst := io.MultiWriter(&cancelWriter{cancel: cancel}, w)
						err := tc.run(ctx, dst, strings.NewReader(tc.data))
						require.ErrorIs(t, err, io.ErrClosedPipe)
						require.ErrorIs(t, err, context.Canceled)
					})
				})
			}
		})
	}
}

func TestStreamPropagatesIOErrors(t *testing.T) {
	compressors := stream.NewMap()
	for _, kind := range compressorKinds {
		t.Run(kind, func(t *testing.T) {
			codec := compressors.Get(kind)
			const data = "snapshot"
			var encoded bytes.Buffer
			require.NoError(t, codec.Compress(t.Context(), &encoded, strings.NewReader(data)))

			t.Run("read during compression", func(t *testing.T) {
				src := &failingReader{reader: strings.NewReader(data), err: test.ErrFailed}
				require.ErrorIs(t, codec.Compress(t.Context(), io.Discard, src), test.ErrFailed)
			})
			t.Run("read during decompression", func(t *testing.T) {
				src := &failingReader{reader: strings.NewReader(encoded.String()), err: test.ErrFailed}
				require.ErrorIs(t, codec.Decompress(t.Context(), io.Discard, src), test.ErrFailed)
			})
			t.Run("verification failure with final bytes and EOF", func(t *testing.T) {
				src := &failingReader{reader: strings.NewReader(encoded.String()), err: errors.Join(io.EOF, test.ErrFailed)}
				require.ErrorIs(t, codec.Decompress(t.Context(), io.Discard, src), test.ErrFailed)
			})
			t.Run("write during decompression", func(t *testing.T) {
				src := strings.NewReader(encoded.String())
				require.ErrorIs(t, codec.Decompress(t.Context(), test.ErrWriter{}, src), test.ErrFailed)
			})
			t.Run("write during compression", func(t *testing.T) {
				eof := &test.TrackingReader{Err: io.EOF}
				src := io.MultiReader(strings.NewReader(data), eof)
				require.ErrorIs(t, codec.Compress(t.Context(), test.ErrWriter{}, src), test.ErrFailed)
				if kind != "none" {
					require.Positive(t, eof.Reads, "failure occurred during encoder finalization after EOF")
				}
			})
			t.Run("short write", func(t *testing.T) {
				src := strings.NewReader(data)
				require.ErrorIs(t, codec.Compress(t.Context(), shortWriter{}, src), io.ErrShortWrite)

				src.Reset(encoded.String())
				require.ErrorIs(t, codec.Decompress(t.Context(), shortWriter{}, src), io.ErrShortWrite)
			})
		})
	}
}

func TestStreamCompressReportsClosedDestination(t *testing.T) {
	compressors := stream.NewMap()
	zw, err := zstd.NewWriter(io.Discard)
	require.NoError(t, err)

	for _, tc := range []struct {
		kind string
		dst  io.WriteCloser
	}{
		{kind: "zstd", dst: zw},
		{kind: "s2", dst: s2.NewWriter(io.Discard)},
		{kind: "snappy", dst: snappy.NewBufferedWriter(io.Discard)},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			_, err := tc.dst.Write([]byte("initial"))
			require.NoError(t, err)
			require.NoError(t, tc.dst.Close())
			_, closedErr := tc.dst.Write([]byte("probe"))
			require.Error(t, closedErr)

			err = compressors.Get(tc.kind).Compress(t.Context(), tc.dst, strings.NewReader("snapshot"))
			require.ErrorIs(t, err, closedErr)
		})
	}
}

func TestDecompressStreamRejectsDamagedData(t *testing.T) {
	compressors := stream.NewMap()
	for _, kind := range []string{"zstd", "s2", "snappy"} {
		t.Run(kind, func(t *testing.T) {
			codec := compressors.Get(kind)
			var encoded bytes.Buffer
			require.NoError(t, codec.Compress(t.Context(), &encoded, strings.NewReader("snapshot")))

			data := encoded.Bytes()
			t.Run("truncated", func(t *testing.T) {
				err := codec.Decompress(t.Context(), io.Discard, bytes.NewReader(data[:len(data)-1]))
				require.Error(t, err)
			})
			t.Run("corrupt", func(t *testing.T) {
				corrupt := bytes.Clone(data)
				corrupt[len(corrupt)-1] ^= 0xff
				err := codec.Decompress(t.Context(), io.Discard, bytes.NewReader(corrupt))
				require.Error(t, err)
			})
		})
	}
}

type streamReader struct {
	reader io.Reader
	closed bool
}

// Read forwards to the source.
func (r *streamReader) Read(p []byte) (int, error) {
	return r.reader.Read(p)
}

// Close records that the source was closed.
func (r *streamReader) Close() error {
	r.closed = true
	return nil
}

type streamBuffer struct {
	data   bytes.Buffer
	closed bool
}

// Write appends to the destination buffer.
func (w *streamBuffer) Write(p []byte) (int, error) {
	return w.data.Write(p)
}

// Close records that the destination was closed.
func (w *streamBuffer) Close() error {
	w.closed = true
	return nil
}

type zeroReader struct{}

// Read fills p with zero bytes.
func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

type zeroCounter struct {
	size int64
}

// Write counts zero bytes and rejects any other data.
func (w *zeroCounter) Write(p []byte) (int, error) {
	if strings.Count(bytes.String(p), "\x00") != len(p) {
		return 0, test.ErrFailed
	}
	w.size += int64(len(p))
	return len(p), nil
}

type cancelWriter struct {
	cancel context.CancelFunc
	writes int
}

// Write accepts the data and cancels the operation.
func (w *cancelWriter) Write(p []byte) (int, error) {
	w.writes++
	w.cancel()
	return len(p), nil
}

type failingReader struct {
	reader *strings.Reader
	err    error
}

// Read returns a failure alongside the last bytes of input.
func (r *failingReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 && r.reader.Len() == 0 {
		return n, r.err
	}
	return n, err
}

type shortWriter struct{}

// Write reports zero bytes written without a corresponding error.
func (shortWriter) Write([]byte) (int, error) {
	return 0, nil
}
