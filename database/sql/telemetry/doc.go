// Package telemetry exposes selected [github.com/XSAM/otelsql] helpers through the go-service
// SQL import tree.
//
// This package keeps repository SQL instrumentation on a go-service import path
// while preserving otelsql behavior for opening instrumented connections,
// instrumenting drivers, and registering DB stats metrics.
//
// Pass options to [Open] or [InstrumentDriver] to customize span names, span and
// measurement attributes, or OpenTelemetry providers. Use [Method] and its
// constants to identify operations in callbacks. SQL spans include query text
// by default for diagnostics, so values written directly in a statement can
// appear in traces. Set DisableQuery in [SpanOptions] to omit the built-in
// query text attribute. Callbacks can still receive query text and arguments.
// [WithTracerProvider] and [WithMeterProvider] apply request exclusions to
// custom providers. Providers supplied through upstream otelsql options own
// their filtering policy.
package telemetry
