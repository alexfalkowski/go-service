// Package token defines the [Generator] and [Verifier] contracts and their shared [Config].
//
// JWT and PASETO sign a new token for the requested audience and subject.
// Verification checks the signature, issuer, audience, time bounds and maximum
// lifetime before returning the non-empty subject.
//
// Opaque generators read a provisioned bearer on each call. Verifiers look up
// its subject in the target service's registry.
//
// HTTP and gRPC each build a verifier map from their configured token kinds.
// A route, method or service policy selects the verifier to use. Configuring
// a verifier alone leaves endpoints public.
package token
