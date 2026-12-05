// Package attributes provides small, stable helpers and aliases for OpenTelemetry
// semantic convention attributes used by go-service.
//
// This package is intentionally thin. It primarily re-exports selected identifiers
// from the vendored OpenTelemetry semantic conventions package. The goal is to
// centralize common resource/telemetry attributes that are used
// across go-service telemetry wiring (logging, metrics, tracing) without requiring
// every package to import semconv directly.
//
// # Resource attributes
//
// go-service telemetry providers commonly attach a Resource describing the running
// service instance. This package exposes helper constructors for common resource
// fields, such as:
//
//   - [HostID]
//   - [ServiceName]
//   - [ServiceVersion]
//   - [DeploymentEnvironmentName]
//
// These helpers return attribute.KeyValue values that can be passed to
// [NewResource].
//
// # Schema URL
//
// SchemaURL is re-exported so resource creation can consistently specify the
// semantic conventions schema used by the attributes.
//
// # Protocol/system identifiers
//
// Some instrumentation requires standard system identifiers (for example RPC system
// names). This package re-exports the gRPC RPC system name constant
// (RPCSystemNameGRPC) and selected attribute keys from semconv.
//
// Database instrumentation can also reuse database-system helpers such as
// DBSystemNameKey and DBSystemNamePostgreSQL instead of importing semconv
// directly.
//
// Filesystem instrumentation uses [NewFilesystemLimitObservable] and
// [NewFilesystemUsageObservable] with the filesystem keys and state values
// from the same semantic conventions version as [SchemaURL].
//
// # Notes
//
// This package does not define new attribute keys. Most helpers are direct aliases
// or wrappers for upstream OpenTelemetry semantic convention identifiers behind
// go-service imports. DeploymentEnvironmentName also normalizes common local
// environment aliases to the stable upstream enum values. For authoritative
// definitions and version-specific details, consult the upstream OpenTelemetry
// semantic conventions documentation for the version vendored by this repository.
package attributes
