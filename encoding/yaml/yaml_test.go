package yaml_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/encoding/codec"
	"github.com/alexfalkowski/go-service/v4/encoding/errors"
	"github.com/alexfalkowski/go-service/v4/encoding/yaml"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/stretchr/testify/require"
)

func TestEncoderWritesEncodedValue(t *testing.T) {
	t.Parallel()

	buffer := test.Pool.Get()
	defer test.Pool.Put(buffer)

	encoder := yaml.NewEncoder()
	msg := map[string]string{"test": "test"}

	require.NoError(t, encoder.Encode(buffer, msg))
	require.Equal(t, "test: test", strings.TrimSpace(buffer.String()))
}

func TestMarshalAndUnmarshalRoundTripValue(t *testing.T) {
	t.Parallel()

	msg := map[string]string{"test": "test"}

	data, err := yaml.Marshal(msg)
	require.NoError(t, err)
	require.Equal(t, "test: test", strings.TrimSpace(bytes.String(data)))

	var actual map[string]string
	require.NoError(t, yaml.Unmarshal(data, &actual))
	require.Equal(t, msg, actual)
}

func TestMarshalReturnsError(t *testing.T) {
	t.Parallel()

	_, err := yaml.Marshal(marshalError{})

	require.ErrorIs(t, err, test.ErrFailed)
}

func TestEncodeReturnsError(t *testing.T) {
	t.Parallel()

	encoder := yaml.NewEncoder()

	require.Error(t, encoder.Encode(test.ErrWriter{}, map[string]string{"test": "test"}))
}

func TestDecoderReadsEncodedValue(t *testing.T) {
	t.Parallel()

	encoder := yaml.NewEncoder()
	var msg map[string]string

	require.NoError(t, encoder.Decode(bytes.NewBufferString("test: test"), &msg))
	require.Equal(t, map[string]string{"test": "test"}, msg)
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	encoder := yaml.NewEncoder()
	msg := &message{}

	err := encoder.Decode(bytes.NewBufferString("test: test\nextra: ignored"), msg)

	require.Error(t, err)
	require.Contains(t, err.Error(), "extra")
}

func TestDecodeDiscardsUnknownFields(t *testing.T) {
	t.Parallel()

	encoder := yaml.NewEncoder()
	msg := &message{}

	require.NoError(t, encoder.Decode(bytes.NewBufferString("test: test\nextra: ignored"), msg, codec.WithDiscardUnknown()))
	require.Equal(t, "test", msg.Test)
}

func TestDecodeRejectsTrailingDocument(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{name: "rejects second YAML document", input: "test: test\n---\ntest: other"},
		{name: "rejects invalid trailing YAML document", input: "test: test\n---\n: invalid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			encoder := yaml.NewEncoder()
			var msg map[string]string

			err := encoder.Decode(bytes.NewBufferString(tt.input), &msg)

			require.ErrorIs(t, err, errors.ErrTrailingData)
		})
	}
}

func TestUnmarshalRejectsTrailingDocument(t *testing.T) {
	t.Parallel()

	var msg map[string]string

	err := yaml.Unmarshal([]byte("test: test\n---\ntest: other"), &msg)

	require.ErrorIs(t, err, errors.ErrTrailingData)
}

type marshalError struct{}

func (m marshalError) MarshalYAML() (any, error) {
	return nil, test.ErrFailed
}

type message struct {
	Test string `yaml:"test"`
}
