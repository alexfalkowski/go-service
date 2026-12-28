package meta

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/meta"
)

// Map is an alias for [meta.Map].
type Map = meta.Map

// Pair is an alias for [meta.Pair].
type Pair = meta.Pair

// Strings exports all stored meta attributes as a string map with unchanged keys.
//
// Standard metadata keys use snake_case. Attributes whose rendered value is empty are skipped.
func Strings(ctx context.Context) Map {
	return meta.Strings(ctx)
}

// Error converts err to a [meta.Value] using err.Error().
func Error(err error) meta.Value {
	return meta.Error(err)
}

// NewPair creates one metadata key/value pair for batched storage updates.
func NewPair(key string, value meta.Value) Pair {
	return meta.NewPair(key, value)
}

// WithAttributes stores all provided metadata pairs on ctx.
func WithAttributes(ctx context.Context, pairs ...Pair) context.Context {
	return meta.WithAttributes(ctx, pairs...)
}
