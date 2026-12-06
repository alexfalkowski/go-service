package metrics

import (
	tls "github.com/alexfalkowski/go-service/v3/crypto/tls/config"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry/header"
	"github.com/alexfalkowski/go-service/v3/telemetry/internal/otlp"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Config configures OpenTelemetry metrics export.
type Config struct {
	// Headers contains exporter/request headers.
	//
	// These headers are primarily used by exporter-based kinds (for example "otlp") to pass
	// authentication and/or routing metadata to a collector.
	//
	// Values may be configured as go-service "source strings" (for example "env:NAME",
	// "file:/path", or a literal value). Resolution is performed by the consumer that
	// prepares configuration for use by the exporter (for example via header.Map.Secrets
	// or header.Map.MustSecrets).
	Headers header.Map `yaml:"headers,omitempty" json:"headers,omitempty" toml:"headers,omitempty"`

	// TLS configures OTLP client transport security.
	//
	// This applies when Kind is "otlp" and Protocol is "grpc", or when Protocol
	// is "http" with an HTTPS URL. Cert, Key, and CA values use go-service source
	// strings.
	TLS *tls.Config `yaml:"tls,omitempty" json:"tls,omitempty" toml:"tls,omitempty"`

	// Prometheus configures Prometheus exporter output shaping.
	//
	// A nil value preserves the current exporter output. This field only
	// applies when Kind is "prometheus".
	Prometheus *PrometheusConfig `yaml:"prometheus,omitempty" json:"prometheus,omitempty" toml:"prometheus,omitempty"`

	// Kind selects the metrics reader/exporter implementation.
	//
	// Supported kinds depend on what the service links in, but this package typically supports:
	//
	//   - "otlp": export metrics via OpenTelemetry OTLP using a periodic reader.
	//   - "prometheus": expose metrics via the Prometheus exporter/reader.
	//
	// If Kind is unknown, reader construction will return an error (see the metrics package's
	// ErrNotFound).
	Kind string `yaml:"kind,omitempty" json:"kind,omitempty" toml:"kind,omitempty" validate:"omitempty,oneof=otlp prometheus"`

	// Protocol selects the OTLP transport protocol.
	//
	// Supported values are "http" and "grpc". When empty, "http" is used.
	// This field only applies when Kind is "otlp".
	Protocol string `yaml:"protocol,omitempty" json:"protocol,omitempty" toml:"protocol,omitempty" validate:"omitempty,oneof=http grpc"`

	// Endpoint is the configured destination for OTLP export.
	//
	// For "otlp" over HTTP, this is the required OTLP/HTTP metrics endpoint URL.
	// For "otlp" over gRPC, this is the required collector host:port endpoint.
	// Standard OpenTelemetry endpoint environment variables are not used as fallbacks;
	// configure this value explicitly through go-service config.
	Endpoint string `yaml:"endpoint,omitempty" json:"endpoint,omitempty" toml:"endpoint,omitempty"`

	// Views configures explicit histogram bucket boundaries for matching OpenTelemetry
	// instruments such as "http.server.request.duration" or "rpc.server.call.duration".
	//
	// Instrument name matching follows OpenTelemetry view semantics and supports
	// "*" wildcards (for example "rpc.*.duration"). Views are evaluated in list
	// order and the first matching view is applied. Boundaries are expressed in the
	// instrument's unit (seconds for duration histograms, bytes for size histograms)
	// and should be listed in increasing order. This package passes configured
	// boundaries to OpenTelemetry unchanged; the SDK reports duplicate or decreasing
	// values through its global error handler and uses its default aggregation for
	// the matching instrument. A nil or empty list keeps the SDK default boundaries,
	// so this field is a no-op unless configured.
	Views []ViewConfig `yaml:"views,omitempty" json:"views,omitempty" toml:"views,omitempty" validate:"omitempty,dive"`

	// HTTPTimeout is the maximum duration allowed for one OTLP/HTTP export request.
	//
	// A zero value uses the OpenTelemetry HTTP exporter default of ten seconds.
	// Negative values are invalid. This field only applies when Kind is "otlp"
	// and Protocol is "http".
	HTTPTimeout time.Duration `yaml:"http_timeout,omitempty" json:"http_timeout,omitempty" toml:"http_timeout,omitempty" validate:"gte=0"`

	// Interval is the OTLP periodic export interval.
	//
	// A zero value keeps the OpenTelemetry SDK default. Nonzero values must use
	// whole-second precision. This field only applies when Kind is "otlp".
	Interval time.Duration `yaml:"interval,omitempty" json:"interval,omitempty" toml:"interval,omitempty" validate:"gte=0,otlp_cadence"`

	// Timeout is the OTLP periodic export timeout.
	//
	// A zero value keeps the OpenTelemetry SDK default. Negative values are
	// invalid. This field only applies when Kind is "otlp".
	Timeout time.Duration `yaml:"timeout,omitempty" json:"timeout,omitempty" toml:"timeout,omitempty" validate:"gte=0"`

	// MaxExportBatchSize is the maximum number of metric data points per OTLP export request.
	//
	// A positive value overrides OTEL_METRIC_EXPORT_MAX_BATCH_SIZE. A zero value
	// uses a positive integer from that environment variable when available and
	// leaves batches unlimited otherwise. Negative values are invalid. This field
	// only applies when Kind is "otlp".
	MaxExportBatchSize int `yaml:"max_export_batch_size,omitempty" json:"max_export_batch_size,omitempty" toml:"max_export_batch_size,omitempty" validate:"gte=0"`
}

// ViewConfig configures explicit histogram bucket boundaries for instruments that
// match Pattern.
//
// Pattern supports OpenTelemetry "*" wildcards. Configured views are evaluated in
// list order, and the first matching view is applied.
type ViewConfig struct {
	// Pattern is an OpenTelemetry instrument name or wildcard pattern.
	Pattern string `yaml:"pattern" json:"pattern" toml:"pattern" validate:"required"`

	// Boundaries are explicit histogram bucket boundaries in the instrument's unit.
	Boundaries []float64 `yaml:"boundaries" json:"boundaries" toml:"boundaries" validate:"min=1"`
}

// PrometheusConfig configures Prometheus exporter output shaping.
//
// A nil *PrometheusConfig preserves the exporter's default output: the
// target_info metric, otel_scope_name/otel_scope_version labels, unit
// suffixes (for example "_seconds", "_bytes"), and "_total" counter
// suffixes are all present. This config only applies when Kind is
// "prometheus".
type PrometheusConfig struct {
	// WithoutSuffixes omits unit suffixes (for example "_seconds", "_bytes") and
	// the "_total" counter suffix from exported metric names.
	//
	// This maps to the upstream exporter's supported WithTranslationStrategy
	// option using otlptranslator.UnderscoreEscapingWithoutSuffixes, which keeps
	// the default name-escaping behavior but drops suffixes. The deprecated
	// per-suffix WithoutUnits/WithoutCounterSuffixes options are not used because
	// upstream steers callers to WithTranslationStrategy instead, which controls
	// both suffix kinds together rather than independently.
	WithoutSuffixes bool `yaml:"without_suffixes,omitempty" json:"without_suffixes,omitempty" toml:"without_suffixes,omitempty"`

	// WithoutTargetInfo omits the target_info metric from exporter output.
	WithoutTargetInfo bool `yaml:"without_target_info,omitempty" json:"without_target_info,omitempty" toml:"without_target_info,omitempty"`

	// WithoutScopeInfo omits otel_scope_name/otel_scope_version labels from exported series.
	WithoutScopeInfo bool `yaml:"without_scope_info,omitempty" json:"without_scope_info,omitempty" toml:"without_scope_info,omitempty"`
}

// IsEnabled reports whether metrics configuration is present.
//
// A nil *[Config] indicates metrics are disabled.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// IsPrometheus reports whether the configured Kind is "prometheus".
func (c *Config) IsPrometheus() bool {
	return c.Kind == "prometheus"
}

// GetProtocol returns the configured OTLP transport protocol.
//
// A nil receiver or an empty value falls back to OTLP/HTTP.
func (c *Config) GetProtocol() string {
	if c == nil || strings.IsEmpty(c.Protocol) {
		return otlp.ProtocolHTTP
	}

	return c.Protocol
}
