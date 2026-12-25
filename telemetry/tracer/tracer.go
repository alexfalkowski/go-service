package tracer

import (
	"github.com/alexfalkowski/go-service/v4/config/client"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/grpc"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v4/telemetry/internal/otlp"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

var (
	enabled      sync.Bool
	noopProvider trace.TracerProvider = noop.NewTracerProvider()
)

// ReadOnlySpan is an alias for [go.opentelemetry.io/otel/sdk/trace.ReadOnlySpan].
type ReadOnlySpan = sdk.ReadOnlySpan

// SpanExporter is an alias for [go.opentelemetry.io/otel/sdk/trace.SpanExporter].
type SpanExporter = sdk.SpanExporter

// Provider is an alias for [trace.TracerProvider].
type Provider = trace.TracerProvider

// Tracer is an alias for [trace.Tracer].
type Tracer = trace.Tracer

// NoopTracer is an alias for [noop.Tracer], whose zero value creates non-recording spans.
type NoopTracer = noop.Tracer

// TracerOption is an alias for [trace.TracerOption].
type TracerOption = trace.TracerOption

// SpanContext is an alias for [trace.SpanContext].
type SpanContext = trace.SpanContext

// SpanContextConfig is an alias for [trace.SpanContextConfig].
type SpanContextConfig = trace.SpanContextConfig

// Span is an alias for [go.opentelemetry.io/otel/trace.Span].
type Span = trace.Span

// SpanStartOption is an alias for [trace.SpanStartOption].
type SpanStartOption = trace.SpanStartOption

// SpanEndOption is an alias for [trace.SpanEndOption].
type SpanEndOption = trace.SpanEndOption

// EventOption is an alias for [trace.EventOption].
type EventOption = trace.EventOption

// SpanStartEventOption is an alias for [trace.SpanStartEventOption].
type SpanStartEventOption = trace.SpanStartEventOption

// SpanKind is an alias for [trace.SpanKind].
type SpanKind = trace.SpanKind

// Link is an alias for [trace.Link].
type Link = trace.Link

// StatusCode is an alias for [go.opentelemetry.io/otel/codes.Code].
type StatusCode = codes.Code

// SpanID is an alias for [trace.SpanID].
type SpanID = trace.SpanID

// SDKProvider is an alias for [go.opentelemetry.io/otel/sdk/trace.TracerProvider].
type SDKProvider = sdk.TracerProvider

// TraceFlags is an alias for [trace.TraceFlags].
type TraceFlags = trace.TraceFlags

// TraceID is an alias for [trace.TraceID].
type TraceID = trace.TraceID

// ProviderOption is an alias for [go.opentelemetry.io/otel/sdk/trace.TracerProviderOption].
type ProviderOption = sdk.TracerProviderOption

// FlagsSampled is an alias for [trace.FlagsSampled].
const FlagsSampled = trace.FlagsSampled

// SpanKindUnspecified is the zero value of [SpanKind].
const SpanKindUnspecified = trace.SpanKindUnspecified

// SpanKindInternal identifies a span for an operation within an application.
const SpanKindInternal = trace.SpanKindInternal

// SpanKindClient identifies a span for an outgoing client request.
const SpanKindClient = trace.SpanKindClient

// SpanKindServer identifies a span for an incoming server request.
const SpanKindServer = trace.SpanKindServer

// SpanKindProducer identifies a span for producing a message.
const SpanKindProducer = trace.SpanKindProducer

// SpanKindConsumer identifies a span for consuming a message.
const SpanKindConsumer = trace.SpanKindConsumer

// StatusCodeUnset is the default OpenTelemetry span status.
const StatusCodeUnset = codes.Unset

// StatusCodeError is the OpenTelemetry span status for an error.
const StatusCodeError = codes.Error

// StatusCodeOK is the OpenTelemetry span status for explicit success.
const StatusCodeOK = codes.Ok

// ContextWithSpanContext returns a copy of parent with sc as the current span context.
func ContextWithSpanContext(parent context.Context, sc SpanContext) context.Context {
	return trace.ContextWithSpanContext(parent, sc)
}

// ContextWithRemoteSpanContext returns a copy of parent with sc set as the
// current remote span context.
func ContextWithRemoteSpanContext(parent context.Context, sc SpanContext) context.Context {
	return trace.ContextWithRemoteSpanContext(parent, sc)
}

// NewSpanContext constructs a SpanContext from config.
func NewSpanContext(config SpanContextConfig) SpanContext {
	return trace.NewSpanContext(config)
}

// SpanContextFromContext returns the [SpanContext] of the span currently active
// in ctx.
//
// The returned SpanContext is invalid (see [SpanContext.IsValid]) when ctx
// carries no span, so callers can treat an untraced context as "no correlation".
func SpanContextFromContext(ctx context.Context) SpanContext {
	return trace.SpanContextFromContext(ctx)
}

// SpanFromContext returns the span currently active in ctx.
func SpanFromContext(ctx context.Context) Span {
	return trace.SpanFromContext(ctx)
}

// NewTracer returns a tracer from provider using name and version as its
// instrumentation scope. A nil provider returns nil.
func NewTracer(name env.Name, version env.Version, provider Provider) Tracer {
	if provider == nil {
		return nil
	}

	return provider.Tracer(name.String(), trace.WithInstrumentationVersion(version.String()))
}

// WithAttributes attaches attributes to a new span or span event.
func WithAttributes(attrs ...attributes.KeyValue) SpanStartEventOption {
	return trace.WithAttributes(attrs...)
}

// WithSpanKind sets the role of a new span in its trace.
func WithSpanKind(kind SpanKind) SpanStartOption {
	return trace.WithSpanKind(kind)
}

// WithNewRoot makes a span start a new trace even when its context has a parent span.
func WithNewRoot() SpanStartOption {
	return trace.WithNewRoot()
}

// NewProvider constructs an OpenTelemetry SDK tracer provider.
//
// It always installs the metadata span processor (see [Meta]) so spans created
// by any instrumentation carry the request/service context used to correlate
// them with logs.
func NewProvider(limit meta.Limit, opts ...ProviderOption) *SDKProvider {
	opts = append([]ProviderOption{sdk.WithSpanProcessor(&metaProcessor{limit: limit})}, opts...)

	return sdk.NewTracerProvider(opts...)
}

// WithSyncer configures a tracer provider to export spans synchronously.
func WithSyncer(exporter SpanExporter) ProviderOption {
	return sdk.WithSyncer(exporter)
}

// NewNoopProvider constructs a no-op tracer provider.
func NewNoopProvider() Provider {
	return noop.NewTracerProvider()
}

// TracerParams declares the dependencies required by Register.
//
// It is intended for go-signal injection and includes service identity fields used to
// populate OpenTelemetry resource attributes.
type TracerParams struct {
	signal.In

	// Lifecycle is used to start and stop the exporter/provider with the application.
	Lifecycle signal.Lifecycle

	// Config enables tracing when non-nil and supplies exporter settings.
	Config *Config

	// FS resolves TLS source strings for OTLP/gRPC exporters.
	FS *os.FS

	// Attributes are optional OpenTelemetry resource attributes attached to traces.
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

	// Limit bounds metadata values attached to spans.
	Limit meta.Limit
}

// Register configures and installs a global OpenTelemetry tracer provider.
//
// When tracing is configured with kind "otlp", Register:
//
//  1. Creates an OTLP trace exporter using [Config.Protocol], [Config.Endpoint], and [Config.Headers].
//  2. Creates an OpenTelemetry resource describing the running service.
//  3. Installs a [go.opentelemetry.io/otel/sdk/trace.TracerProvider] globally.
//  4. Appends lifecycle hooks to start the exporter on application start and to
//     shut down the provider/exporter on application stop.
//
// If Config is nil or Kind is empty, Register installs the noop provider. Unknown
// non-empty kinds return ErrNotFound.
//
// Shutdown errors are intentionally ignored to avoid blocking other stop hooks.
func Register(params TracerParams) error {
	if !params.Config.IsEnabled() {
		setProvider(noopProvider, false)
		return nil
	}

	switch params.Config.Kind {
	case "otlp":
		address, err := otlp.ResolveEndpoint(otlp.Config{
			Protocol: params.Config.GetProtocol(),
			Endpoint: params.Config.Endpoint,
			Headers:  params.Config.Headers,
			TLS:      params.Config.TLS,
		})
		if err != nil {
			return prefix(err)
		}

		exporter, err := newOTLPExporter(params, address)
		if err != nil {
			return prefix(err)
		}
		attrs := attributes.NewResource(
			params.Attributes,
			params.ID.String(),
			params.Name.String(),
			params.Version.String(),
			params.Environment.String(),
		)

		providerOpts := []sdk.TracerProviderOption{sdk.WithResource(attrs), sdk.WithBatcher(exporter, batchSpanProcessorOptions(params.Config)...)}
		sampler, err := newSampler(params.Config.Sampler)
		if err != nil {
			return err
		}
		if sampler != nil {
			providerOpts = append(providerOpts, sdk.WithSampler(sampler))
		}

		provider := NewProvider(params.Limit, providerOpts...)
		setProvider(provider, true)

		params.Lifecycle.Append(signal.Hook{
			OnStart: func(ctx context.Context) error {
				return prefix(exporter.Start(ctx))
			},
			OnStop: func(ctx context.Context) error {
				// Do not return error as this will stop all others.
				_ = provider.Shutdown(ctx)
				_ = exporter.Shutdown(ctx)
				setProvider(noopProvider, false)

				return nil
			},
		})

		return nil
	default:
		return ErrNotFound
	}
}

func newOTLPExporter(params TracerParams, address string) (*otlptrace.Exporter, error) {
	switch params.Config.GetProtocol() {
	case otlp.ProtocolGRPC:
		opts := []otlptracegrpc.Option{otlptracegrpc.WithHeaders(params.Config.Headers), otlptracegrpc.WithEndpoint(address)}
		if params.Config.TLS == nil {
			opts = append(opts, otlptracegrpc.WithInsecure())
		} else {
			conf, err := client.NewConfig(params.FS, params.Config.TLS)
			if err != nil {
				return nil, err
			}
			opts = append(opts, otlptracegrpc.WithTLSCredentials(grpc.NewTLS(conf)))
		}
		return otlptrace.NewUnstarted(otlptracegrpc.NewClient(opts...)), nil
	default:
		httpClient, err := otlp.NewHTTPClient(params.FS, params.Config.TLS, params.Config.HTTPTimeout)
		if err != nil {
			return nil, err
		}
		opts := []otlptracehttp.Option{
			otlptracehttp.WithHTTPClient(httpClient),
			otlptracehttp.WithHeaders(params.Config.Headers),
			otlptracehttp.WithEndpointURL(address),
		}
		return otlptrace.NewUnstarted(otlptracehttp.NewClient(opts...)), nil
	}
}

// IsEnabled reports whether this package has registered tracing as enabled.
func IsEnabled() bool {
	return enabled.Load()
}

func batchSpanProcessorOptions(cfg *Config) []sdk.BatchSpanProcessorOption {
	opts := make([]sdk.BatchSpanProcessorOption, 0, 4)
	if cfg.BatchTimeout > 0 {
		opts = append(opts, sdk.WithBatchTimeout(cfg.BatchTimeout.Duration()))
	}
	if cfg.ExportTimeout > 0 {
		opts = append(opts, sdk.WithExportTimeout(cfg.ExportTimeout.Duration()))
	}
	if cfg.MaxQueueSize > 0 {
		opts = append(opts, sdk.WithMaxQueueSize(cfg.MaxQueueSize))
	}
	if cfg.MaxExportBatchSize > 0 {
		opts = append(opts, sdk.WithMaxExportBatchSize(cfg.MaxExportBatchSize))
	}

	return opts
}

func newSampler(cfg *SamplerConfig) (sdk.Sampler, error) {
	if !cfg.IsEnabled() {
		return nil, nil
	}
	if cfg.Ratio < 0 || cfg.Ratio > 1 {
		return nil, ErrInvalidSampler
	}

	switch cfg.Kind {
	case "always_on":
		return sdk.AlwaysSample(), nil
	case "always_off":
		return sdk.NeverSample(), nil
	case "ratio":
		return sdk.ParentBased(sdk.TraceIDRatioBased(cfg.Ratio)), nil
	default:
		return nil, ErrInvalidSampler
	}
}
