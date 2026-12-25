package attributes

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/strings"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/dbconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/systemconv"
	"go.opentelemetry.io/otel/trace"
)

// SchemaURL is the OpenTelemetry semantic conventions schema URL used by this package.
//
// It is an alias of [semconv.SchemaURL] and is typically passed to
// [resource.NewWithAttributes] to declare which semantic-convention schema
// version the provided attributes follow.
const SchemaURL = semconv.SchemaURL

// SystemDeviceNameKey identifies the device that backs a filesystem.
const SystemDeviceNameKey = semconv.SystemDeviceNameKey

// SystemFilesystemMountpointKey identifies the directory where a filesystem is mounted.
const SystemFilesystemMountpointKey = semconv.SystemFilesystemMountpointKey

// SystemFilesystemModeKey identifies a filesystem's mount mode.
const SystemFilesystemModeKey = semconv.SystemFilesystemModeKey

// SystemFilesystemTypeKey identifies the type of a filesystem, such as ext4.
const SystemFilesystemTypeKey = semconv.SystemFilesystemTypeKey

// SystemFilesystemStateKey identifies the space usage state of a filesystem measurement.
const SystemFilesystemStateKey = semconv.SystemFilesystemStateKey

// SystemFilesystemStateFree labels space available to an unprivileged process.
var SystemFilesystemStateFree = semconv.SystemFilesystemStateFree

// SystemFilesystemStateReserved labels free space reserved by the filesystem.
var SystemFilesystemStateReserved = semconv.SystemFilesystemStateReserved

// SystemFilesystemStateUsed labels space in use on the filesystem.
var SystemFilesystemStateUsed = semconv.SystemFilesystemStateUsed

// NewFilesystemLimitObservable creates the standard system.filesystem.limit instrument
// with [systemconv.NewFilesystemLimitObservable].
func NewFilesystemLimitObservable(meter metric.Meter, opts ...metric.Int64ObservableUpDownCounterOption) (systemconv.FilesystemLimitObservable, error) {
	return systemconv.NewFilesystemLimitObservable(meter, opts...)
}

// NewFilesystemUsageObservable creates the standard system.filesystem.usage instrument
// with [systemconv.NewFilesystemUsageObservable].
func NewFilesystemUsageObservable(meter metric.Meter, opts ...metric.Int64ObservableUpDownCounterOption) (systemconv.FilesystemUsageObservable, error) {
	return systemconv.NewFilesystemUsageObservable(meter, opts...)
}

// Key aliases [attribute.Key] for callers that want to work with OpenTelemetry
// attribute keys through this package without importing attribute directly.
//
// It is primarily useful when building additional semantic-convention helpers in
// packages that already depend on telemetry/attributes.
type Key = attribute.Key

// KeyValue aliases [attribute.KeyValue] for callers that want to exchange
// OpenTelemetry attributes through this package without importing attribute
// directly.
//
// Functions in this package return KeyValue-compatible values.
type KeyValue = attribute.KeyValue

// Set is an alias for [attribute.Set].
type Set = attribute.Set

// Resource aliases [resource.Resource] for callers that want to exchange
// OpenTelemetry resources through this package without importing the SDK
// resource package directly.
type Resource = resource.Resource

// Map contains configured OpenTelemetry resource attributes.
//
// Values are plain labels, not go-service source strings. Provider identity
// attributes added by [NewResource], including host.id, service.instance.id,
// service.name, service.version, and deployment.environment.name, take
// precedence over duplicate configured keys.
type Map map[string]string

// Strings converts a string map into OpenTelemetry string attributes.
//
// It lets callers turn a set of key/value strings, such as request metadata,
// into span or log attributes without importing the attribute package directly.
// It returns no attributes for an empty map.
func Strings(values map[string]string) []KeyValue {
	attrs := make([]KeyValue, 0, len(values))
	for key, value := range values {
		attrs = append(attrs, attribute.String(key, value))
	}

	return attrs
}

// Record attaches attrs to the span active in ctx.
//
// It returns early for empty attrs. When ctx carries no span, the attributes
// are applied to a non-recording span, which discards them, so callers can
// stamp the current span unconditionally.
func Record(ctx context.Context, attrs ...KeyValue) {
	if len(attrs) == 0 {
		return
	}

	trace.SpanFromContext(ctx).SetAttributes(attrs...)
}

// DBSystemNamePostgreSQL identifies PostgreSQL as the value of the
// db.system.name semantic-convention attribute.
//
// It is an alias of [semconv.DBSystemNamePostgreSQL] and is a fully-formed
// [attribute.KeyValue] that can be attached directly to spans, metrics, logs, or
// resources.
var DBSystemNamePostgreSQL = semconv.DBSystemNamePostgreSQL

// RPCSystemNameGRPC identifies gRPC as the RPC system for semantic conventions.
//
// It is an alias of [semconv.RPCSystemNameGRPC] and is commonly used by
// instrumentation to label RPC-related telemetry consistently. The exported
// value is already an [attribute.KeyValue] and can be attached directly.
var RPCSystemNameGRPC = semconv.RPCSystemNameGRPC

// DBSystemNameKey identifies the semantic convention key for a database system.
//
// It is an alias of [semconv.DBSystemNameKey] and is commonly used by SQL
// instrumentation to attach the database system name consistently.
//
// Callers typically use [DBSystemNameKey.String]("postgresql") or reuse one of the
// predeclared attribute values such as DBSystemNamePostgreSQL.
var DBSystemNameKey = semconv.DBSystemNameKey

// DBOperationNameKey identifies the operation performed by a database client.
const DBOperationNameKey = semconv.DBOperationNameKey

// ErrorTypeKey identifies the type of error a measurement reports.
const ErrorTypeKey = semconv.ErrorTypeKey

// DBClientOperationDurationName returns the standard database operation duration metric name.
func DBClientOperationDurationName() string {
	return (dbconv.ClientOperationDuration{}).Name()
}

// DBClientConnectionPoolName returns a db.client.connection.pool.name attribute
// with value name.
//
// This is a thin wrapper around [semconv.DBClientConnectionPoolName] and is
// typically used when registering SQL connection-pool metrics.
//
// Parameters:
//   - name: the connection pool name, unique within the instrumented
//     application
func DBClientConnectionPoolName(name string) attribute.KeyValue {
	return semconv.DBClientConnectionPoolName(name)
}

// HostID returns a host.id attribute with value val.
//
// This is a thin wrapper around [semconv.HostID] and is typically used when
// constructing a Resource to describe the running service instance.
//
// Parameters:
//   - val: the host identifier reported for the current process or machine
func HostID(val string) attribute.KeyValue {
	return semconv.HostID(val)
}

// ServiceInstanceID returns a service.instance.id attribute with value val.
//
// This is a thin wrapper around [semconv.ServiceInstanceID] and is typically
// used when constructing a Resource to describe the running service instance.
// Unlike host.id, this is the OpenTelemetry-recommended attribute for
// correlating telemetry from the same replica across logs, metrics, and traces.
//
// Parameters:
//   - val: the per-instance identifier reported for the running service instance
func ServiceInstanceID(val string) attribute.KeyValue {
	return semconv.ServiceInstanceID(val)
}

// ServiceName returns a service.name attribute with value name.
//
// This is a thin wrapper around [semconv.ServiceName] and is typically used when
// constructing a Resource to describe the running service.
//
// Parameters:
//   - name: the logical service name to report in telemetry
func ServiceName(name string) attribute.KeyValue {
	return semconv.ServiceName(name)
}

// ServiceVersion returns a service.version attribute with value version.
//
// This is a thin wrapper around [semconv.ServiceVersion] and is typically used when
// constructing a Resource to describe the running service.
//
// Parameters:
//   - version: the version string to report for the running service build
func ServiceVersion(version string) attribute.KeyValue {
	return semconv.ServiceVersion(version)
}

// DeploymentEnvironmentName returns a deployment.environment.name attribute for env.
//
// It case-insensitively maps common environment names onto the stable OpenTelemetry enum values:
// "prod" and "production" become "production"; "stage" and "staging" become
// "staging"; "qa", "test", and "testing" become "test"; "dev" and
// "development" become "development". Unknown or empty values default to
// "development".
//
// It is typically used when constructing a Resource to describe the deployment
// environment.
//
// Parameters:
//   - env: the deployment environment name, such as "prod" or "staging"
func DeploymentEnvironmentName(env string) attribute.KeyValue {
	switch strings.ToLower(env) {
	case "prod", "production":
		return semconv.DeploymentEnvironmentNameProduction
	case "stage", "staging":
		return semconv.DeploymentEnvironmentNameStaging
	case "qa", "test", "testing":
		return semconv.DeploymentEnvironmentNameTest
	case "dev", "development":
		return semconv.DeploymentEnvironmentNameDevelopment
	}

	return semconv.DeploymentEnvironmentNameDevelopment
}

// NewResource constructs the OpenTelemetry resource used by go-service providers.
//
// Configured resource attributes are added first, then the fixed go-service
// identity attributes, host.id, service.instance.id, service.name,
// service.version, and deployment.environment.name, are appended so they win
// on duplicate keys.
func NewResource(attrs Map, id, name, version, environment string) *Resource {
	resourceAttrs := make([]attribute.KeyValue, 0, len(attrs)+5)
	for key, value := range attrs {
		resourceAttrs = append(resourceAttrs, attribute.String(key, value))
	}

	resourceAttrs = append(resourceAttrs,
		HostID(id),
		ServiceInstanceID(id),
		ServiceName(name),
		ServiceVersion(version),
		DeploymentEnvironmentName(environment),
	)

	return resource.NewWithAttributes(SchemaURL, resourceAttrs...)
}
