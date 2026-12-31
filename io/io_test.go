package io_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/stretchr/testify/require"
)

func TestNewSectionReaderReadsOnlyItsSection(t *testing.T) {
	source := bytes.NewReader([]byte("[hello]"))
	reader := io.NewSectionReader(source, 1, 5)

	data, _, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, "hello", bytes.String(data))
}

func TestNewOffsetWriterWritesAtTheGivenOffset(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "offset-*")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, file.Close())
	})
	_, err = file.WriteString("abcdef")
	require.NoError(t, err)

	writer := io.NewOffsetWriter(file, 2)
	written, err := writer.Write([]byte("XY"))
	require.NoError(t, err)
	require.Equal(t, 2, written)

	data := make([]byte, 6)
	_, err = file.ReadAt(data, 0)
	require.NoError(t, err)
	require.Equal(t, "abXYef", bytes.String(data))
}

func TestMultiReaderReadsInOrder(t *testing.T) {
	first := bytes.NewReader([]byte("hello"))
	second := bytes.NewReader([]byte(" world"))

	data, _, err := io.ReadAll(io.MultiReader(first, second))
	require.NoError(t, err)
	require.Equal(t, "hello world", bytes.String(data))
}

func TestMultiWriterWritesToEveryDestination(t *testing.T) {
	first := test.Pool.Get()
	defer test.Pool.Put(first)
	second := test.Pool.Get()
	defer test.Pool.Put(second)

	message := "hello"
	written, err := io.MultiWriter(first, second).Write([]byte(message))
	require.NoError(t, err)
	require.Equal(t, len(message), written)
	require.Equal(t, message, first.String())
	require.Equal(t, message, second.String())
}

func TestTeeReaderCopiesOnlyBytesRead(t *testing.T) {
	source := bytes.NewReader([]byte("hello world"))
	buffer := test.Pool.Get()
	defer test.Pool.Put(buffer)

	data := make([]byte, 5)
	_, err := io.ReadFull(io.TeeReader(source, buffer), data)
	require.NoError(t, err)
	require.Equal(t, "hello", bytes.String(data))
	require.Equal(t, "hello", buffer.String())
}

func TestCopyBufferCopiesCompleteInput(t *testing.T) {
	message := "hello world"
	source := io.LimitReader(bytes.NewReader([]byte(message)), int64(len(message)))
	buffer := test.Pool.Get()
	defer test.Pool.Put(buffer)

	written, err := io.CopyBuffer(io.MultiWriter(buffer), source, make([]byte, 3))
	require.NoError(t, err)
	require.Equal(t, int64(len(message)), written)
	require.Equal(t, message, buffer.String())
}

func TestCopyBufferRejectsEmptyBuffer(t *testing.T) {
	source := bytes.NewReader([]byte("hello"))
	require.Panics(t, func() {
		_, _ = io.CopyBuffer(io.Discard, source, []byte{})
	})
}

func TestCopyNCopiesOnlyRequestedBytes(t *testing.T) {
	source := bytes.NewReader([]byte("hello world"))
	buffer := test.Pool.Get()
	defer test.Pool.Put(buffer)

	written, err := io.CopyN(buffer, source, 5)
	require.NoError(t, err)
	require.Equal(t, int64(5), written)
	require.Equal(t, "hello", buffer.String())
}

func TestReadAtLeastChecksMinimumBytesRead(t *testing.T) {
	message := "hello"
	for _, tt := range []struct {
		name    string
		minimum int
		wantErr error
	}{
		{name: "minimum met with room in buffer", minimum: 3},
		{name: "minimum exceeds available bytes", minimum: 6, wantErr: io.ErrUnexpectedEOF},
	} {
		t.Run(tt.name, func(t *testing.T) {
			source := bytes.NewReader([]byte(message))
			data := make([]byte, 8)

			read, err := io.ReadAtLeast(source, data, tt.minimum)
			require.ErrorIs(t, err, tt.wantErr)
			require.Equal(t, len(message), read)
			require.Equal(t, message, bytes.String(data[:read]))
		})
	}
}

func TestWriteStringWritesCompleteString(t *testing.T) {
	buffer := test.Pool.Get()
	defer test.Pool.Put(buffer)

	value := "hello"
	written, err := io.WriteString(buffer, value)
	require.NoError(t, err)
	require.Equal(t, len(value), written)
	require.Equal(t, value, buffer.String())
}
