// Package telemetry exposes selected [github.com/XSAM/otelsql] helpers through the go-service
// SQL import tree.
//
// This package keeps repository SQL instrumentation on a go-service import path
// while preserving otelsql behavior for opening instrumented connections,
// wrapping drivers, and registering DB stats metrics.
//
// Pass options to [Open] or [WrapDriver] to customize span names, span and
// measurement attributes, or OpenTelemetry providers. Use [Method] and its
// constants to identify operations in callbacks. The DisableQuery field of
// [SpanOptions] controls the built-in query text attribute. Callbacks can still
// receive query text and arguments.
package telemetry
