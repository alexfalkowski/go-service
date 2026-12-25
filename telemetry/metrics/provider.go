package metrics

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics/fs"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
	"go.opentelemetry.io/contrib/instrumentation/host"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel/metric"
	sdk "go.opentelemetry.io/otel/sdk/metric"
)

var (
	enabled      sync.Bool
	noopProvider MeterProvider = NewNoopMeterProvider()
)

// MeterProviderParams declares the dependencies required by NewMeterProvider.
//
// It is intended for go-signal injection and includes service identity fields used to
// populate OpenTelemetry resource attributes.
type MeterProviderParams struct {
	signal.In

	// Lifecycle is used to start instrumentation and to shut down the meter
	// provider with the application.
	Lifecycle signal.Lifecycle

	// Reader is the SDK reader/exporter that NewMeterProvider will attach to the provider.
	// A nil reader disables metrics even when Config is set.
	Reader sdk.Reader

	// Config enables metrics when non-nil and supplies exporter settings.
	Config *Config

	// Attributes are optional OpenTelemetry resource attributes attached to metrics.
	Attributes attributes.Map `optional:"true"`

	// ID is the host identifier used for the resource's host.id attribute.
	ID env.ID

	// Name is the service name used for the resource's service.name attribute.
	Name env.Name

	// Version is the service version used for the resource's service.version attribute.
	Version env.Version

	// Environment is the deployment environment name used for the resource's
	// deployment.environment.name attribute.
	Environment env.Environment
}

// NewMeterProvider constructs and installs a global OpenTelemetry MeterProvider.
//
// When metrics are enabled (`params.Config != nil`) and a non-nil Reader is provided,
// NewMeterProvider:
//
//  1. Creates an OpenTelemetry resource describing the running service.
//  2. Constructs an SDK *[go.opentelemetry.io/otel/sdk/metric.MeterProvider] with the provided reader.
//  3. Installs it globally via [go.opentelemetry.io/otel.SetMeterProvider].
//  4. Registers lifecycle hooks:
//     - OnStart: starts runtime, host, and Linux filesystem instrumentation using this provider
//     - OnStop: shuts down the provider
//
// Provider shutdown errors are intentionally ignored to avoid blocking other stop hooks.
//
// If metrics are disabled or Reader is nil, it installs and returns the package noop provider.
func NewMeterProvider(params MeterProviderParams) MeterProvider {
	if !params.Config.IsEnabled() || params.Reader == nil {
		setMeterProvider(noopProvider, false)
		return noopProvider
	}

	attrs := attributes.NewResource(
		params.Attributes,
		params.ID.String(),
		params.Name.String(),
		params.Version.String(),
		params.Environment.String(),
	)
	options := []sdk.Option{sdk.WithReader(params.Reader), sdk.WithResource(attrs)}
	if views := configViews(params.Config); len(views) > 0 {
		options = append(options, sdk.WithView(views...))
	}

	provider := sdk.NewMeterProvider(options...)
	setMeterProvider(provider, true)

	params.Lifecycle.Append(signal.Hook{
		OnStart: func(_ context.Context) error {
			meter := provider.Meter(ScopeName, metric.WithSchemaURL(attributes.SchemaURL))
			err := errors.Join(
				runtime.Start(runtime.WithMeterProvider(provider)),
				host.Start(host.WithMeterProvider(provider)),
				fs.Start(meter),
			)

			return prefix(err)
		},
		OnStop: func(ctx context.Context) error {
			// Do not return error as this will stop all others.
			_ = provider.Shutdown(ctx)
			setMeterProvider(noopProvider, false)

			return nil
		},
	})

	return provider
}

// IsEnabled reports whether this package has registered metrics as enabled.
func IsEnabled() bool {
	return enabled.Load()
}

// NewManualReader constructs an OpenTelemetry SDK manual metric reader.
func NewManualReader() sdk.Reader {
	return sdk.NewManualReader()
}

// configViews builds one first-match view from the configured view list. It
// returns nil when no views are configured, leaving the OpenTelemetry SDK
// default boundaries in place.
func configViews(cfg *Config) []sdk.View {
	if cfg == nil || len(cfg.Views) == 0 {
		return nil
	}

	views := make([]sdk.View, 0, len(cfg.Views))
	for _, cfg := range cfg.Views {
		views = append(views, sdk.NewView(
			sdk.Instrument{Name: cfg.Pattern, Kind: sdk.InstrumentKindHistogram},
			sdk.Stream{Aggregation: sdk.AggregationExplicitBucketHistogram{Boundaries: cfg.Boundaries}},
		))
	}

	return []sdk.View{func(instrument sdk.Instrument) (sdk.Stream, bool) {
		for _, view := range views {
			if stream, ok := view(instrument); ok {
				return stream, true
			}
		}

		return sdk.Stream{}, false
	}}
}
