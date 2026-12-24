package grpc

import (
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/health"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module wires the gRPC transport stack into [github.com/alexfalkowski/go-signal/v2].
//
// It composes constructors and registrations required to run a gRPC server and to support common
// cross-cutting concerns used by go-service:
//
//   - transport registration for TLS filesystem access ([Register])
//   - server-side rate limiting wiring ([NewServerLimiter])
//   - default token service and explicit method verifiers ([NewToken], [NewVerifierMap])
//   - token generator/verifier adapters for interceptor wiring
//     ([github.com/alexfalkowski/go-service/v3/transport/grpc/token.NewGenerator],
//     [github.com/alexfalkowski/go-service/v3/transport/grpc/token.NewVerifier])
//   - server construction ([NewServer]) and service registration (`registrar`)
//   - health service wiring ([github.com/alexfalkowski/go-service/v3/transport/grpc/health.Module])
//
// This module uses [signal.BeforeRegister] to run [Register] so constructors invoked during registration
// can resolve TLS sources from the configured filesystem.
var Module = signal.Module(
	signal.BeforeRegister(Register),
	signal.Constructor(NewServerLimiter),
	signal.Constructor(NewToken),
	signal.Constructor(NewVerifierMap),
	signal.Constructor(grpc.NewMethodPolicy),
	signal.Constructor(token.NewGenerator),
	signal.Constructor(token.NewVerifier),
	signal.Constructor(NewServer),
	signal.Constructor(registrar),
	signal.Constructor(serviceRegistrar),
	health.Module,
)
