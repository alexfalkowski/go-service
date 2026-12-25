package test

import "github.com/alexfalkowski/go-service/v4/crypto/rand"

// Rand is the shared random generator for tests.
var Rand = rand.NewGenerator(rand.NewReader())

// ErrRand is a random generator whose reads always return [ErrFailed].
var ErrRand = rand.NewGenerator(&ErrReaderCloser{})
