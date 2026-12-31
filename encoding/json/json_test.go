package json_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/encoding/codec"
	"github.com/alexfalkowski/go-service/v4/encoding/errors"
	"github.com/alexfalkowski/go-service/v4/encoding/json"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/stretchr/testify/require"
)

func TestEncoderWritesEncodedValue(t *testing.T) {
	t.Parallel()

	buffer := test.Pool.Get()
	defer test.Pool.Put(buffer)

	encoder := json.NewEncoder()
	msg := map[string]string{"test": "test"}

	require.NoError(t, encoder.Encode(buffer, msg))
	require.JSONEq(t, "{\"test\":\"test\"}", bytes.String(bytes.TrimSpace(test.Pool.Copy(buffer))))
}

func TestEncodeReturnsError(t *testing.T) {
	t.Parallel()

	buffer := test.Pool.Get()
	defer test.Pool.Put(buffer)

	encoder := json.NewEncoder()

	require.Error(t, encoder.Encode(buffer, func() {}))
}

func TestDecoderReadsEncodedValue(t *testing.T) {
	t.Parallel()

	encoder := json.NewEncoder()
	var msg map[string]string

	require.NoError(t, encoder.Decode(bytes.NewBufferString("{\"test\":\"test\"}"), &msg))
	require.Equal(t, map[string]string{"test": "test"}, msg)
}

func TestDecodeAcceptsTrailingWhitespace(t *testing.T) {
	t.Parallel()

	encoder := json.NewEncoder()
	var msg map[string]string

	require.NoError(t, encoder.Decode(bytes.NewBufferString("{\"test\":\"test\"} \n\t"), &msg))
	require.Equal(t, map[string]string{"test": "test"}, msg)
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	encoder := json.NewEncoder()
	msg := &message{}

	err := encoder.Decode(bytes.NewBufferString("{\"test\":\"test\",\"extra\":\"ignored\"}"), msg)

	require.Error(t, err)
	require.Contains(t, err.Error(), "extra")
}

func TestDecodeDiscardsUnknownFields(t *testing.T) {
	t.Parallel()

	encoder := json.NewEncoder()
	msg := &message{}

	require.NoError(t, encoder.Decode(bytes.NewBufferString(`{"test":"test","extra":"ignored"}`), msg, codec.WithDiscardUnknown()))
	require.Equal(t, "test", msg.Test)
}

func TestDecodeRejectsTrailingData(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{name: "rejects trailing non-JSON data", input: `{"test":"test"} garbage`},
		{name: "rejects second JSON value", input: `{"test":"test"}{"test":"other"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			encoder := json.NewEncoder()
			var msg map[string]string

			err := encoder.Decode(bytes.NewBufferString(tt.input), &msg)

			require.ErrorIs(t, err, errors.ErrTrailingData)
		})
	}
}

func TestMarshalProducesEncodedValue(t *testing.T) {
	t.Parallel()

	msg := map[string]string{"test": "test"}

	data, err := json.Marshal(msg)
	require.NoError(t, err)
	require.JSONEq(t, "{\"test\":\"test\"}", bytes.String(data))
	require.Contains(t, bytes.String(data), "\n  \"test\": \"test\"\n")
}

func TestMarshalReturnsError(t *testing.T) {
	t.Parallel()

	_, err := json.Marshal(func() {})

	require.Error(t, err)
}

func TestUnmarshalRestoresValue(t *testing.T) {
	t.Parallel()

	var msg map[string]string

	require.NoError(t, json.Unmarshal([]byte("{\"test\":\"test\"}"), &msg))
	require.Equal(t, map[string]string{"test": "test"}, msg)
}

func TestUnmarshalRejectsTrailingData(t *testing.T) {
	t.Parallel()

	var msg map[string]string

	err := json.Unmarshal([]byte("{\"test\":\"test\"}{\"extra\":\"value\"}"), &msg)

	require.ErrorIs(t, err, errors.ErrTrailingData)
}

type message struct {
	Test string `json:"test"`
}
