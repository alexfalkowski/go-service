// Package token provides token generation and verification helpers used by go-service.
//
// This package defines common token concepts and shared helpers used by concrete
// token implementations (for example JWT and PASETO).
//
// It also provides a small facade type ([Token]) that delegates token generation
// and verification to the configured implementation so callers can depend on a
// single entry point and select a token kind explicitly.
//
// # Supported token kinds
//
// The top-level [Token] facade supports the following kinds:
//
//   - "jwt": JSON Web Tokens signed using Ed25519 (see the transport/token/jwt package).
//   - "opaque": clients read a provisioned credential from token.opaque.bearer.
//     Servers verify it against their token.opaque.tokens registry (see the transport/token/opaque package).
//   - "paseto": PASETO v4 public tokens (see the transport/token/paseto package).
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
// # Route and method policies
//
// HTTP routes and gRPC methods opt in through
// [github.com/alexfalkowski/go-service/v4/transport/auth.Kind]. Without a route,
// method or service requirement, the server skips verification and access control.
// Each transport uses [Config.Kinds] and [NewToken] to build its own verifiers.
// Configuring a verifier alone leaves endpoints public.
//
// # Configuration and enablement
//
// Omit the token block or configure one or more implementations.
// [NewToken] returns nil for an absent config, auth.None or an unknown kind.
// [Token.Generate] and [Token.Verify] return
// [github.com/alexfalkowski/go-service/v4/transport/token/errors.ErrInvalidConfig] when
// the receiver is nil or the selected nested configuration is missing.
package token
