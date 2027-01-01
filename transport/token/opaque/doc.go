// Package opaque handles service-scoped bearer credentials.
//
// [Token.Generate] reads the client's provisioned bearer. [Token.Verify]
// checks the bearer against the registry loaded at server startup and
// returns its subject.
package opaque
