package stream

import (
	"maps"

	"github.com/alexfalkowski/go-service/v3/compress/stream/none"
	"github.com/alexfalkowski/go-service/v3/compress/stream/s2"
	"github.com/alexfalkowski/go-service/v3/compress/stream/snappy"
	"github.com/alexfalkowski/go-service/v3/compress/stream/zstd"
	"github.com/alexfalkowski/go-service/v3/slices"
)

// NewMap constructs a Map with the default streaming codecs "zstd", "s2",
// "snappy", and "none". Use [Map.Register] to add or replace a codec.
func NewMap() *Map {
	return &Map{
		compressors: map[string]Compressor{
			"zstd":   zstd.NewCompressor(),
			"s2":     s2.NewCompressor(),
			"snappy": snappy.NewCompressor(),
			"none":   none.NewCompressor(),
		},
	}
}

// Map provides lookup and registration of streaming compressors by kind.
// Register codecs during initialization, before concurrent use.
type Map struct {
	compressors map[string]Compressor
}

// Register associates kind with compressor, replacing any existing registration.
func (m *Map) Register(kind string, compressor Compressor) {
	m.compressors[kind] = compressor
}

// Get returns the compressor registered for kind. It returns nil for a nil
// receiver or an unavailable kind.
func (m *Map) Get(kind string) Compressor {
	if m == nil {
		return nil
	}
	return m.compressors[kind]
}

// Keys returns the registered kinds in unspecified order, including kinds
// registered with a nil compressor.
func (m *Map) Keys() []string {
	return slices.Collect(maps.Keys(m.compressors))
}
