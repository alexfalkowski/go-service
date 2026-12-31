package bytes_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/encoding/json"
	"github.com/stretchr/testify/require"
)

func TestMustParseSizePanicsForInvalidInput(t *testing.T) {
	t.Parallel()

	require.Panics(t, func() { bytes.MustParseSize("test") })
}

func TestDefaultSizeIsFourMegabytes(t *testing.T) {
	t.Parallel()

	require.Equal(t, 4*bytes.MB, bytes.DefaultSize)
}

func TestSizeTextRoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		size bytes.Size
	}{
		{name: "decimal boundary", text: "4000000B", size: bytes.MustParseSize("4MB")},
		{name: "above byte boundary", text: "1001B", size: bytes.Size(1001)},
		{name: "binary megabyte", text: "1048576B", size: bytes.Size(1048576)},
		{name: "below decimal megabyte", text: "999999B", size: bytes.Size(999999)},
		{name: "above decimal megabyte", text: "1000001B", size: bytes.Size(1000001)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			text, err := tt.size.MarshalText()
			require.NoError(t, err)
			require.Equal(t, tt.text, bytes.String(text))

			var decoded bytes.Size
			require.NoError(t, decoded.UnmarshalText(text))
			require.Equal(t, tt.size, decoded)
		})
	}
}

func TestSizeJSONRoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		size bytes.Size
	}{
		{name: "byte size", text: `"64B"`, size: bytes.MustParseSize("64B")},
		{name: "binary megabyte", text: `"1048576B"`, size: bytes.Size(1048576)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data, err := json.Marshal(tt.size)
			require.NoError(t, err)
			require.Equal(t, tt.text, bytes.String(data))

			var decoded bytes.Size
			require.NoError(t, json.Unmarshal(data, &decoded))
			require.Equal(t, tt.size, decoded)
		})
	}
}

func TestSizeUnmarshalTextRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	var size bytes.Size

	for _, input := range []string{"not-a-size", "bad1"} {
		text := []byte(input)
		err := size.UnmarshalText(text)
		require.Error(t, err)
		clear(text)
		require.ErrorContains(t, err, input)
	}
}

func TestSizeUnmarshalJSONRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{name: "null", input: "null"},
		{name: "number", input: "5"},
		{name: "object", input: "{}"},
		{name: "invalid string value", input: `"bad"`},
		{name: "malformed string", input: `"`},
		{name: "go raw string", input: "`64B`"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var size bytes.Size

			err := json.Unmarshal([]byte(tt.input), &size)
			require.Error(t, err)
		})
	}
}

func TestSizeUnmarshalJSONAcceptsWhitespace(t *testing.T) {
	t.Parallel()

	var size bytes.Size

	err := json.Unmarshal([]byte(" \n\t\"64B\" \n\t"), &size)
	require.NoError(t, err)
	require.Equal(t, bytes.Size(64), size)
}

func TestValidateConfigSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		size    bytes.Size
		wantErr bool
	}{
		{name: "negative", size: -1, wantErr: true},
		{name: "zero"},
		{name: "default", size: bytes.DefaultSize},
		{name: "max", size: bytes.MaxConfigSize},
		{name: "oversized", size: bytes.MaxConfigSize + 1, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := bytes.ValidateConfigSize(tt.size)
			if tt.wantErr {
				require.ErrorIs(t, err, bytes.ErrInvalidConfigSize)
				return
			}

			require.NoError(t, err)
		})
	}
}

func TestSizeZeroValueEncoding(t *testing.T) {
	t.Parallel()

	var size bytes.Size

	text, err := size.MarshalText()
	require.NoError(t, err)
	require.Equal(t, "0B", bytes.String(text))

	data, err := json.Marshal(size)
	require.NoError(t, err)
	require.Equal(t, `"0B"`, bytes.String(data))
}
