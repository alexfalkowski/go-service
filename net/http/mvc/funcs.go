package mvc

import (
	"log/slog"

	"github.com/alexfalkowski/go-service/v3/net/http/mvc/internal/templates"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/go-sprout/sprout"
)

// FunctionMap aliases [sprout.FunctionMap] for use with MVC templates.
type FunctionMap = sprout.FunctionMap

// Registry aliases [sprout.Registry] for supplying additional template functions.
type Registry = sprout.Registry

// FunctionMapParams defines dependencies used to build a [FunctionMap].
type FunctionMapParams struct {
	signal.In

	// Logger records sprout function map events.
	Logger *slog.Logger

	// Registries adds optional template function registries to the function map.
	Registries []Registry `optional:"true"`
}

// NewFunctionMap builds a [FunctionMap] with common sprout registries enabled.
//
// It panics if any provided or built-in sprout registry cannot be added.
// List of registries can be found at https://docs.atom.codes/sprout/registries/list-of-all-registries
func NewFunctionMap(params FunctionMapParams) FunctionMap {
	return templates.NewFunctionMap(params.Logger, params.Registries)
}
