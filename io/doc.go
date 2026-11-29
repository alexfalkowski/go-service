// Package io provides small wrappers and helpers around the standard library io and io/fs packages.
//
// The primary purpose of this package is to offer a stable go-service import path for commonly used
// io primitives.
//
// This package exposes the standard io API, including [Reader], [Writer], [MultiReader],
// [MultiWriter], and [Copy]. Callers can use these primitives through the go-service import
// path with standard-library behavior.
//
// All exports from [io/fs] are available as aliases or wrappers, including [Sub],
// [ReadFile], [ReadDir], [Glob], [Stat], and [WalkDir], with standard-library behavior.
// The walk sentinels are exposed as [ErrSkipAll] and [ErrSkipDir].
//
// This package also provides small repository-specific helpers. [Resetter] is a local abstraction
// for values that can be reset before reuse, and [ReadAll] captures an entire stream and returns
// both the bytes and a fresh [ReadCloser] over those bytes for re-reading.
//
// In short, use this package when you want:
//   - stable aliases for common stream and read-only filesystem interfaces,
//   - a shared [Resetter] abstraction for reusable buffers/readers, or
//   - convenience helpers built on top of standard I/O behavior.
package io
