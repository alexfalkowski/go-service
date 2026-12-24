// Package feature integrates OpenFeature with go-service applications.
//
// Request *[github.com/open-feature/go-sdk/openfeature.Client] in your constructor to evaluate flags. The client uses your service name.
//
// To use a provider, add a constructor for [github.com/open-feature/go-sdk/openfeature.FeatureProvider] to your application module.
// The constructor can read provider settings from the injected *[Config]. The feature configuration alone does not select a provider.
// The framework registers the provider at startup and shuts down the process-wide OpenFeature SDK when the application stops.
//
// # Telemetry hooks
//
// When both an OpenFeature provider and a metrics provider are available, [Register] installs
// OpenTelemetry hooks for OpenFeature so evaluations can emit metrics and traces. If no FeatureProvider
// is present, [Register] returns before installing hooks.
//
// Trace event attributes are produced by the upstream OpenFeature OpenTelemetry hook. They may include
// OpenFeature semantic-convention fields such as the targeting key and evaluated flag value. Treat
// feature trace data as operational telemetry and protect exporter/back-end access accordingly.
package feature
