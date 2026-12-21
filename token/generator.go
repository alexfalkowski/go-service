package token

// Generator supplies authentication tokens for outbound requests.
//
// JWT and PASETO generators sign a new token. Opaque generators read a
// provisioned bearer credential.
//
// # Parameters
//
// Generate accepts two identity inputs:
//
//   - aud: the intended audience for the token (who the token is meant for).
//   - sub: the subject identifier (who/what the token represents).
//
// In claim-based token formats (for example JWT/PASETO), aud and sub are
// typically encoded into standard claims.
//
// Opaque tokens ignore both parameters. The destination service looks up
// the subject in its registry.
//
// # Return value
//
// Generate returns the serialized token bytes. For text-based token formats,
// these bytes are typically UTF-8 encoded.
//
// # Errors
//
// Generate returns an error if it cannot read the configured credential
// or sign the requested token.
type Generator interface {
	// Generate returns a token for the given audience and subject.
	Generate(aud, sub string) ([]byte, error)
}
