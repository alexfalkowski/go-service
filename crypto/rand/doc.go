// Package rand provides cryptographically secure random helpers and wiring for go-service.
//
// This package wraps crypto/rand and provides a Generator that can produce raw
// random bytes and random text tokens.
//
// Use [Generator.Text] for a random base32 string, [Generator.GenerateText] for
// alphanumeric text of a chosen length, and [Generator.GenerateBytes] for binary data.
package rand
