// Package token provides token generation and verification helpers used by go-service.
//
// This package defines common token concepts and shared helpers used by concrete
// token implementations (for example JWT and PASETO).
//
// It also provides a small facade type ([Token]) that delegates token generation
// and verification to the configured implementation so callers can depend on a
// single entry point when the token kind is selected by configuration.
//
// # Supported token kinds
//
// The top-level [Token] facade supports the following kinds, selected by
// [Config.Kind]:
//
//   - "jwt": JSON Web Tokens signed using Ed25519 (see the token/jwt package).
//   - "opaque": clients read a provisioned credential from token.opaque.bearer.
//     Servers verify it against their token.opaque.tokens registry (see the token/opaque package).
//   - "paseto": PASETO v4 public tokens (see the token/paseto package).
//
// Concrete packages document their own token formats, claims, cryptographic
// algorithms, and validation semantics.
//
// # Cross-kind verification consistency
//
// JWT and PASETO share the same high-level verification
// contract where their formats overlap:
//
//   - generated tokens bind the requested audience to the token,
//   - verification requires the expected audience to match,
//   - generated tokens include an issued-at time and expiration,
//   - verification rejects tokens that are not currently valid, and
//   - verification rejects tokens whose signed lifetime exceeds the verifier's
//     configured Expiration.
//
// For JWT and PASETO, the returned identity is the non-empty subject claim
// ("sub").
//
// # Facade behavior and unknown kinds
//
// The [Token] facade is intentionally conservative when [Config.Kind] is
// unknown:
//
//   - [Token.Generate] returns (nil, [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig]).
//   - [Token.Verify] returns ([strings.Empty], [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig]).
//
// This makes "unknown token kind" fail closed instead of behaving like "feature
// disabled" in wiring scenarios. Callers should treat ErrInvalidConfig as a
// startup or deployment configuration issue.
//
// # Configuration and enablement
//
// The standard startup path through
// [github.com/alexfalkowski/go-service/v3/config.NewConfig] validates that the
// nested JWT, opaque, or PASETO block matching [Config.Kind] is present. Direct
// callers that construct [Config] without validation remain fail-closed:
// [Token.Generate] and [Token.Verify] return
// [github.com/alexfalkowski/go-service/v3/token/errors.ErrInvalidConfig] when
// the selected nested configuration is missing.
package token
