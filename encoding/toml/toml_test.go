package toml_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/encoding/codec"
	"github.com/alexfalkowski/go-service/v4/encoding/toml"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/stretchr/testify/require"
)

func TestEncoderWritesEncodedValue(t *testing.T) {
	t.Parallel()

	buffer := test.Pool.Get()
	defer test.Pool.Put(buffer)

	encoder := toml.NewEncoder()
	msg := map[string]string{"test": "test"}

	require.NoError(t, encoder.Encode(buffer, msg))
	require.Equal(t, `test = "test"`, strings.TrimSpace(buffer.String()))
}

func TestMarshalAndUnmarshalRoundTripValue(t *testing.T) {
	t.Parallel()

	msg := map[string]string{"test": "test"}

	data, err := toml.Marshal(msg)
	require.NoError(t, err)
	require.Equal(t, `test = "test"`, strings.TrimSpace(bytes.String(data)))

	var actual map[string]string
	require.NoError(t, toml.Unmarshal(data, &actual))
	require.Equal(t, msg, actual)
}

func TestMarshalReturnsError(t *testing.T) {
	t.Parallel()

	_, err := toml.Marshal(func() {})

	require.Error(t, err)
}

func TestEncodeReturnsError(t *testing.T) {
	t.Parallel()

	buffer := test.Pool.Get()
	defer test.Pool.Put(buffer)

	encoder := toml.NewEncoder()

	require.Error(t, encoder.Encode(buffer, func() {}))
}

func TestDecoderReadsEncodedValue(t *testing.T) {
	t.Parallel()

	encoder := toml.NewEncoder()
	var msg map[string]string

	require.NoError(t, encoder.Decode(bytes.NewBufferString(`test = "test"`), &msg))
	require.Equal(t, map[string]string{"test": "test"}, msg)
}

func TestDecodeRejectsUndecodedMetadata(t *testing.T) {
	t.Parallel()

	encoder := toml.NewEncoder()
	msg := &message{}

	err := encoder.Decode(bytes.NewBufferString("test = \"test\"\nextra = \"ignored\""), msg)

	require.Error(t, err)
	require.Contains(t, err.Error(), "extra")
}

func TestDecodeDiscardsUndecodedMetadata(t *testing.T) {
	t.Parallel()

	encoder := toml.NewEncoder()
	msg := &message{}

	require.NoError(t, encoder.Decode(bytes.NewBufferString("test = \"test\"\nextra = \"ignored\""), msg, codec.WithDiscardUnknown()))
	require.Equal(t, "test", msg.Test)
}

type message struct {
	Test string `toml:"test"`
}
