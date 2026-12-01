package strings

import (
	"iter"
	"strings"

	"github.com/alexfalkowski/go-service/v3/slices"
)

// Empty is the empty string constant.
//
// It is provided as a named constant for readability and reuse.
const Empty = ""

// Space is the single ASCII space character (" ").
//
// It is provided as a named constant for readability and reuse.
const Space = " "

// Builder is an alias of [strings.Builder].
type Builder = strings.Builder

// Reader is an alias of [strings.Reader].
//
// It is provided so go-service code can depend on a consistent import path while
// preserving standard library semantics.
type Reader = strings.Reader

// Replacer is an alias of [strings.Replacer].
//
// It is provided so go-service code can depend on a consistent import path while
// preserving standard library semantics.
type Replacer = strings.Replacer

// Contains reports whether substr is within s.
//
// This is a thin wrapper around [strings.Contains] and does not change semantics.
func Contains(s, substr string) bool {
	return strings.Contains(s, substr)
}

// Count counts the number of non-overlapping instances of substr in s.
//
// This is a thin wrapper around [strings.Count] and does not change semantics.
func Count(s, substr string) int {
	return strings.Count(s, substr)
}

// LastIndex returns the index of the last instance of substr in s, or -1 if
// substr is not present in s.
//
// This is a thin wrapper around [strings.LastIndex] and does not change semantics.
func LastIndex(s, substr string) int {
	return strings.LastIndex(s, substr)
}

// Cut slices s around the first instance of sep, returning the text before and
// after sep.
//
// The returned boolean reports whether sep was found.
//
// This is a thin wrapper around [strings.Cut] and does not change semantics.
func Cut(s, sep string) (string, string, bool) {
	return strings.Cut(s, sep)
}

// CutAfter slices s around the first instance of sep and returns the text after sep.
//
// If sep is not present, it returns [Empty].
func CutAfter(s, sep string) string {
	_, after, _ := Cut(s, sep)
	return after
}

// Fields wraps [strings.Fields] without changing its semantics.
func Fields(s string) []string {
	return strings.Fields(s)
}

// SplitSeq returns an iterator over all substrings of s separated by sep.
//
// This is a thin wrapper around [strings.SplitSeq] and does not change semantics.
func SplitSeq(s, sep string) iter.Seq[string] {
	return strings.SplitSeq(s, sep)
}

// HasPrefix reports whether s begins with prefix.
//
// This is a thin wrapper around [strings.HasPrefix] and does not change semantics.
func HasPrefix(s, prefix string) bool {
	return strings.HasPrefix(s, prefix)
}

// HasSuffix wraps [strings.HasSuffix] without changing its semantics.
func HasSuffix(s, suffix string) bool {
	return strings.HasSuffix(s, suffix)
}

// Repeat returns a new string consisting of count copies of s.
//
// This is a thin wrapper around [strings.Repeat] and does not change semantics.
func Repeat(s string, count int) string {
	return strings.Repeat(s, count)
}

// NewReader returns a new Reader reading from s.
//
// This is a thin wrapper around [strings.NewReader] and does not change semantics.
func NewReader(s string) *Reader {
	return strings.NewReader(s)
}

// NewReplacer returns a new Replacer from pairs of old and new strings.
//
// This is a thin wrapper around [strings.NewReplacer] and does not change semantics.
func NewReplacer(oldnew ...string) *Replacer {
	return strings.NewReplacer(oldnew...)
}

// ReplaceAll returns a copy of s with all non-overlapping instances of o replaced by n.
//
// This is a thin wrapper around [strings.ReplaceAll] and does not change semantics.
func ReplaceAll(s, o, n string) string {
	return strings.ReplaceAll(s, o, n)
}

// ToLower returns s with all Unicode letters mapped to their lower case.
//
// This is a thin wrapper around [strings.ToLower] and does not change semantics.
func ToLower(s string) string {
	return strings.ToLower(s)
}

// ToUpper wraps [strings.ToUpper] without changing its semantics.
func ToUpper(s string) string {
	return strings.ToUpper(s)
}

// Trim returns a slice of s with all leading and trailing Unicode code points
// contained in cutset removed.
//
// This is a thin wrapper around [strings.Trim] and does not change semantics.
func Trim(s, cutset string) string {
	return strings.Trim(s, cutset)
}

// TrimFunc wraps [strings.TrimFunc] without changing its semantics.
func TrimFunc(s string, f func(rune) bool) string {
	return strings.TrimFunc(s, f)
}

// TrimLeft wraps [strings.TrimLeft] without changing its semantics.
func TrimLeft(s, cutset string) string {
	return strings.TrimLeft(s, cutset)
}

// TrimLeftFunc wraps [strings.TrimLeftFunc] without changing its semantics.
func TrimLeftFunc(s string, f func(rune) bool) string {
	return strings.TrimLeftFunc(s, f)
}

// TrimPrefix wraps [strings.TrimPrefix] without changing its semantics.
func TrimPrefix(s, prefix string) string {
	return strings.TrimPrefix(s, prefix)
}

// TrimRight wraps [strings.TrimRight] without changing its semantics.
func TrimRight(s, cutset string) string {
	return strings.TrimRight(s, cutset)
}

// TrimRightFunc wraps [strings.TrimRightFunc] without changing its semantics.
func TrimRightFunc(s string, f func(rune) bool) string {
	return strings.TrimRightFunc(s, f)
}

// TrimSpace returns s with all leading and trailing white space removed.
//
// White space is defined by Unicode.
//
// This is a thin wrapper around [strings.TrimSpace] and does not change semantics.
func TrimSpace(s string) string {
	return strings.TrimSpace(s)
}

// TrimSuffix wraps [strings.TrimSuffix] without changing its semantics.
func TrimSuffix(s, suffix string) string {
	return strings.TrimSuffix(s, suffix)
}

// IsEmpty reports whether s is empty.
//
// This is equivalent to len(s) == 0, but provided for readability at call sites.
func IsEmpty(s string) bool {
	return len(s) == 0
}

// IsAnyEmpty reports whether any of ss are empty.
//
// It returns true when at least one element of ss has length 0.
// With no values, it returns false.
func IsAnyEmpty(ss ...string) bool {
	return slices.ContainsFunc(ss, IsEmpty)
}

// Join joins ss with sep, taking the separator before the values to join.
//
// This is equivalent to strings.Join(ss, sep), but it accepts variadic input so
// callers can avoid allocating a slice at the call site when they already have
// discrete string values. With no values, it returns [Empty].
func Join(sep string, ss ...string) string {
	return strings.Join(ss, sep)
}

// Concat concatenates ss without a separator.
//
// This is equivalent to Join(Empty, ss...).
func Concat(ss ...string) string {
	return Join(Empty, ss...)
}

// CutColon splits s on the first ":" and returns the parts before and after.
//
// If ":" is not present, before is the original input and after is [Empty].
// The returned boolean reports whether ":" was found.
//
// This helper is commonly used by go-service "source string" conventions where a
// value is prefixed with a kind such as "env:NAME" or "file:/path".
func CutColon(s string) (string, string, bool) {
	return Cut(s, ":")
}
