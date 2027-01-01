package http

import (
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/content"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/net/http/rest"
	"github.com/alexfalkowski/go-service/v4/net/http/rpc"
	"github.com/alexfalkowski/go-service/v4/transport/http/health"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/telemetry/metrics"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module composes HTTP routing, content codecs, MVC, REST, RPC, authentication,
// rate limiting, metrics and health endpoints for [NewServer].
//
// [signal.BeforeRegister] registers the TLS filesystem and builds the HTTP
// verifiers before any server binds a listener. REST and RPC share the streaming
// limits from [Config] and the server's shutdown signal.
var Module = signal.Module(
	signal.BeforeRegister(Register, registerVerifierMap),
	http.Module,
	content.Module,
	mvc.Module,
	signal.Constructor(newStreamOptions),
	rest.Module,
	rpc.Module,
	signal.Constructor(NewServerLimiter, NewVerifierMap),
	session.Module,
	signal.Constructor(NewServer),
	metrics.Module,
	health.Module,
)
