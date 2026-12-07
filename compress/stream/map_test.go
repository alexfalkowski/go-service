package stream_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/compress/stream"
	"github.com/alexfalkowski/go-service/v3/compress/stream/none"
	"github.com/alexfalkowski/go-service/v3/compress/stream/s2"
	"github.com/alexfalkowski/go-service/v3/compress/stream/snappy"
	"github.com/alexfalkowski/go-service/v3/compress/stream/zstd"
	"github.com/alexfalkowski/go-service/v3/module"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/stretchr/testify/require"
)

var compressorKinds = []string{"zstd", "s2", "snappy", "none"}

func TestMapGetReturnsNilForUnavailableKind(t *testing.T) {
	t.Parallel()

	var unavailable *stream.Map
	require.Nil(t, unavailable.Get("zstd"))
	require.Nil(t, stream.NewMap().Get("unknown"))
}

func TestMapRegistersAndReplacesStreamingCompressors(t *testing.T) {
	t.Parallel()

	compressors := stream.NewMap()
	require.ElementsMatch(t, compressorKinds, compressors.Keys())

	custom := none.NewCompressor()
	compressors.Register("custom", custom)
	require.Same(t, custom, compressors.Get("custom"))

	replacement := zstd.NewCompressor()
	compressors.Register("custom", replacement)
	require.Same(t, replacement, compressors.Get("custom"))

	compressors.Register("custom", nil)
	require.Nil(t, compressors.Get("custom"))
	require.Contains(t, compressors.Keys(), "custom")
}

func TestModuleProvidesDefaultStreamMap(t *testing.T) {
	t.Parallel()

	expected := map[string]stream.Compressor{
		"zstd":   zstd.NewCompressor(),
		"s2":     s2.NewCompressor(),
		"snappy": snappy.NewCompressor(),
		"none":   none.NewCompressor(),
	}

	for _, tc := range []struct {
		name   string
		option signal.Option
	}{
		{name: "stream module", option: stream.Module},
		{name: "library bundle", option: module.Library},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var compressors *stream.Map
			_, err := signal.NewApp(tc.option, signal.Register(func(value *stream.Map) { compressors = value }))
			require.NoError(t, err)

			require.ElementsMatch(t, compressorKinds, compressors.Keys())
			for kind, compressor := range expected {
				require.IsType(t, compressor, compressors.Get(kind), kind)
			}
		})
	}
}
