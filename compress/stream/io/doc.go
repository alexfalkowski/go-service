// Package io provides I/O helpers for streaming compression codecs.
//
// The [Reader], [Writer], and [WriteCloser] aliases let codecs use common I/O
// interfaces and the streaming helpers from the same import.
//
// The helpers take the context first, followed by the source, destination, and
// codec where applicable.
//
// [NewReader] and [NewWriter] wrap caller-owned streams so [Copy] can check
// cancellation while using a fixed-size buffer. Interrupting a blocked read
// or write depends on the underlying reader or writer.
//
// [Encode] and [EncodeSegments] close encoders to finalize output and preserve
// destination write failures. [Decode] requires synchronous source reads and
// preserves their errors even when a decoder replaces them with format errors.
// If cancellation interrupts I/O, callers can inspect both errors with errors.Is.
// A failed operation can leave partial output in the destination.
package io
