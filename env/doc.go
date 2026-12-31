// Package env provides service identity values derived from environment variables and defaults.
//
// This package defines small types and constructors for common identity fields that are used across
// go-service for consistent naming/versioning and outbound metadata, such as:
//   - service name ([Name])
//   - service version ([Version])
//   - service instance id ([ID])
//   - service user id ([UserID])
//   - HTTP User-Agent value ([UserAgent])
//
// # Environment variable overrides
//
// Constructors in this package typically prefer a non-empty environment variable override and otherwise
// fall back to a derived default:
//
//   - SERVICE_NAME: overrides the service name when non-empty (otherwise executable name)
//   - SERVICE_VERSION: overrides the service version when non-empty (otherwise build/runtime version)
//   - SERVICE_ID: overrides the service instance id when non-empty (otherwise generated)
//   - SERVICE_USER_ID: overrides the service user id when non-empty (otherwise "service:<name>")
//
// Request the identity values your service needs in its constructors. Use their String methods to get the text for a log field or an outbound request.
package env
