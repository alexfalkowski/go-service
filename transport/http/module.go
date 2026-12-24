package http

import (
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/content"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/rest"
	"github.com/alexfalkowski/go-service/v3/net/http/rpc"
	"github.com/alexfalkowski/go-service/v3/transport/http/health"
	"github.com/alexfalkowski/go-service/v3/transport/http/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v3/transport/http/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module composes HTTP routing, content codecs, MVC, REST, RPC, authentication,
// rate limiting, metrics and health endpoints for [NewServer].
//
// [Register] runs before other registrations so constructors can resolve TLS
// sources from the configured filesystem. REST and RPC share the streaming
// limits from [Config] and the server's shutdown signal.
var Module = signal.Module(
	signal.BeforeRegister(Register),
	http.Module,
	content.Module,
	mvc.Module,
	signal.Constructor(newStreamOptions),
	rest.Module,
	rpc.Module,
	signal.Constructor(NewServerLimiter),
	signal.Constructor(NewTokenMap),
	signal.Constructor(NewToken),
	signal.Constructor(NewVerifierMap),
	token.Module,
	signal.Constructor(NewServer),
	metrics.Module,
	health.Module,
)
