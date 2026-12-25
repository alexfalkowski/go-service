package grpc

import (
	"github.com/alexfalkowski/go-service/v4/net/grpc"
	"github.com/alexfalkowski/go-service/v4/transport/grpc/health"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module wires the gRPC transport stack into [github.com/alexfalkowski/go-signal/v2].
//
// It composes constructors and registrations required to run a gRPC server and to support common
// cross-cutting concerns used by go-service:
//
//   - transport registration for TLS filesystem access ([Register])
//   - server-side rate limiting wiring ([NewServerLimiter])
//   - verifiers for explicit method and service policies ([NewVerifierMap])
//   - server construction ([NewServer]) and service registration (`registrar`)
//   - health service wiring ([github.com/alexfalkowski/go-service/v4/transport/grpc/health.Module])
//
// This module uses [signal.BeforeRegister] to run [Register] so constructors invoked during registration
// can resolve TLS sources from the configured filesystem.
var Module = signal.Module(
	signal.BeforeRegister(Register),
	signal.Constructor(NewServerLimiter),
	signal.Constructor(NewVerifierMap),
	signal.Constructor(grpc.NewMethodPolicy),
	signal.Constructor(NewServer),
	signal.Constructor(registrar),
	signal.Constructor(serviceRegistrar),
	health.Module,
)
