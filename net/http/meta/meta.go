package meta

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/meta"
)

// Map is an alias for [meta.Map].
type Map = meta.Map

// Strings exports all stored meta attributes as a string map with unchanged keys.
//
// Standard metadata keys use snake_case. Attributes whose rendered value is empty are skipped.
func Strings(ctx context.Context) Map {
	return meta.Strings(ctx)
}
