//go:build !linux

package fs

import "go.opentelemetry.io/otel/metric"

// Start returns successfully without registering filesystem metrics on this platform.
func Start(_ metric.MeterProvider) error { return nil }
