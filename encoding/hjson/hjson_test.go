package hjson_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/encoding/codec"
	"github.com/alexfalkowski/go-service/v4/encoding/hjson"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/stretchr/testify/require"
)

func TestEncoderWritesEncodedValue(t *testing.T) {
	t.Parallel()

	encoder := hjson.NewEncoder()
	buf := &bytes.Buffer{}

	require.NoError(t, encoder.Encode(buf, &message{Test: "test"}))
	require.Contains(t, buf.String(), "test")
}

func TestMarshalAndUnmarshalRoundTripValue(t *testing.T) {
	t.Parallel()

	data, err := hjson.Marshal(&message{Test: "test"})
	require.NoError(t, err)
	require.Contains(t, bytes.String(data), "test")

	msg := &message{}
	require.NoError(t, hjson.Unmarshal(data, msg))
	require.Equal(t, "test", msg.Test)
}

func TestMarshalReturnsError(t *testing.T) {
	t.Parallel()

	_, err := hjson.Marshal(func() {})

	require.Error(t, err)
}

func TestEncodeReturnsError(t *testing.T) {
	t.Parallel()

	encoder := hjson.NewEncoder()
	buf := &bytes.Buffer{}

	require.Error(t, encoder.Encode(buf, func() {}))
}

func TestEncodeReturnsWriteError(t *testing.T) {
	t.Parallel()

	encoder := hjson.NewEncoder()

	require.ErrorIs(t, encoder.Encode(test.ErrWriter{}, &message{Test: "test"}), test.ErrFailed)
}

func TestDecoderReadsEncodedValue(t *testing.T) {
	t.Parallel()

	encoder := hjson.NewEncoder()
	msg := &message{}

	require.NoError(t, encoder.Decode(bytes.NewBufferString("{\n  // hjson comment\n  test: test\n}\n"), msg))
	require.Equal(t, "test", msg.Test)
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	encoder := hjson.NewEncoder()
	msg := &message{}

	err := encoder.Decode(bytes.NewBufferString("{\n  test: test\n  extra: ignored\n}\n"), msg)

	require.Error(t, err)
	require.Contains(t, err.Error(), "extra")
}

func TestDecodeDiscardsUnknownFields(t *testing.T) {
	t.Parallel()

	encoder := hjson.NewEncoder()
	msg := &message{}

	require.NoError(t, encoder.Decode(bytes.NewBufferString("{\n  test: test\n  extra: ignored\n}\n"), msg, codec.WithDiscardUnknown()))
	require.Equal(t, "test", msg.Test)
}

func TestDecodeReturnsReadError(t *testing.T) {
	t.Parallel()

	encoder := hjson.NewEncoder()
	msg := &message{}

	require.ErrorIs(t, encoder.Decode(&test.ErrReaderCloser{}, msg), test.ErrFailed)
}

func TestDecodeRejectsDuplicateKeys(t *testing.T) {
	t.Parallel()

	encoder := hjson.NewEncoder()
	msg := &message{}

	err := encoder.Decode(bytes.NewBufferString("{\n  test: first\n  test: second\n}\n"), msg)
	require.Error(t, err)
	require.Contains(t, strings.ToLower(err.Error()), "duplicate")
}

func TestUnmarshalRejectsDuplicateKeys(t *testing.T) {
	t.Parallel()

	msg := &message{}

	err := hjson.Unmarshal([]byte("{\n  test: first\n  test: second\n}\n"), msg)
	require.Error(t, err)
	require.Contains(t, strings.ToLower(err.Error()), "duplicate")
}

type message struct {
	Test string `json:"test"`
}
