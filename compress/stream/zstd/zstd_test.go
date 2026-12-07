package zstd_test

import (
	"encoding/hex"
	"testing"

	"github.com/alexfalkowski/go-service/v3/bytes"
	stream "github.com/alexfalkowski/go-service/v3/compress/stream/zstd"
	"github.com/alexfalkowski/go-service/v3/compress/zstd"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/stretchr/testify/require"
)

func TestDecompressReadsStandardFrames(t *testing.T) {
	t.Parallel()

	// Generated with zstd --check --stream-size=23 -c from the string below.
	const data = "DuckDB snapshot fixture"
	const frame = "28b52ffd2417b900004475636b444220736e617073686f742066697874757265db8a21cc"
	encoded, err := hex.DecodeString(frame + frame)
	require.NoError(t, err)

	var dst bytes.Buffer
	err = stream.NewCompressor().Decompress(t.Context(), &dst, bytes.NewReader(encoded))
	require.NoError(t, err)
	require.Equal(t, data+data, dst.String())
}

func TestDecompressReadsByteSliceCodecFrames(t *testing.T) {
	t.Parallel()

	const data = "DuckDB snapshot fixture"
	encoded, err := zstd.NewCompressor().Compress(strings.Bytes(data), bytes.KB)
	require.NoError(t, err)

	var dst bytes.Buffer
	err = stream.NewCompressor().Decompress(t.Context(), &dst, bytes.NewReader(encoded))
	require.NoError(t, err)
	require.Equal(t, data, dst.String())
}

func TestCompressWritesStandardFrame(t *testing.T) {
	t.Parallel()

	cmp := stream.NewCompressor()
	for _, tc := range []struct {
		name string
		data string
	}{
		{name: "empty"},
		{name: "snapshot", data: "DuckDB snapshot fixture"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var dst bytes.Buffer
			require.NoError(t, cmp.Compress(t.Context(), &dst, strings.NewReader(tc.data)))
			magic := []byte{0x28, 0xb5, 0x2f, 0xfd}
			require.GreaterOrEqual(t, dst.Len(), len(magic))
			require.Equal(t, magic, dst.Bytes()[:len(magic)])

			decoded, err := zstd.NewCompressor().Decompress(dst.Bytes(), bytes.KB)
			require.NoError(t, err)
			require.Equal(t, tc.data, bytes.String(decoded))
		})
	}
}

func TestDecompressRejectsOversizedWindow(t *testing.T) {
	t.Parallel()

	// A standard frame header with a 512 MiB decoder window.
	header := []byte{0x28, 0xb5, 0x2f, 0xfd, 0x00, 0x98}
	err := stream.NewCompressor().Decompress(t.Context(), io.Discard, bytes.NewReader(header))
	require.ErrorIs(t, err, zstd.ErrWindowSizeExceeded)
}
