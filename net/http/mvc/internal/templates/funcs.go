package templates

import (
	"log/slog"

	"github.com/alexfalkowski/go-service/v3/runtime"
	"github.com/go-sprout/sprout"
	"github.com/go-sprout/sprout/registry/conversion"
	"github.com/go-sprout/sprout/registry/maps"
	"github.com/go-sprout/sprout/registry/numeric"
	"github.com/go-sprout/sprout/registry/regex"
	"github.com/go-sprout/sprout/registry/slices"
	"github.com/go-sprout/sprout/registry/std"
	"github.com/go-sprout/sprout/registry/strings"
	"github.com/go-sprout/sprout/registry/time"
)

// NewFunctionMap builds the MVC function map with the supplied and built-in registries.
// It panics if registration fails.
func NewFunctionMap(logger *slog.Logger, registries []sprout.Registry) sprout.FunctionMap {
	handler := sprout.New(sprout.WithLogger(logger), sprout.WithSafeFuncs(true))

	runtime.Must(handler.AddRegistries(registries...))
	runtime.Must(handler.AddRegistry(conversion.NewRegistry()))
	runtime.Must(handler.AddRegistry(std.NewRegistry()))
	runtime.Must(handler.AddRegistry(maps.NewRegistry()))
	runtime.Must(handler.AddRegistry(numeric.NewRegistry()))
	runtime.Must(handler.AddRegistry(regex.NewRegistry()))
	runtime.Must(handler.AddRegistry(slices.NewRegistry()))
	runtime.Must(handler.AddRegistry(strings.NewRegistry()))
	runtime.Must(handler.AddRegistry(time.NewRegistry()))

	return handler.Build()
}
