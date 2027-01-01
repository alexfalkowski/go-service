package module

import (
	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/cache"
	"github.com/alexfalkowski/go-service/v4/compress"
	"github.com/alexfalkowski/go-service/v4/config"
	"github.com/alexfalkowski/go-service/v4/crypto"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/encoding"
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/feature"
	"github.com/alexfalkowski/go-service/v4/health"
	"github.com/alexfalkowski/go-service/v4/id"
	"github.com/alexfalkowski/go-service/v4/net/http/content"
	"github.com/alexfalkowski/go-service/v4/sync"
	"github.com/alexfalkowski/go-service/v4/telemetry"
	"github.com/alexfalkowski/go-service/v4/telemetry/otlp"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport"
	"github.com/alexfalkowski/go-service/v4/transport/http"
	"github.com/alexfalkowski/go-service/v4/transport/http/hooks"
	"github.com/alexfalkowski/go-service/v4/transport/limiter"
	"github.com/alexfalkowski/go-service/v4/transport/token"
	"github.com/alexfalkowski/go-signal/v2"
)

// Library provides a baseline go-signal module intended for reuse by both servers and clients.
//
// It wires common, transport-agnostic dependencies that many subsystems build upon:
//   - [env.Module] (ID/UserAgent/UserID constructors; Name and Version are supplied by CLI wiring or custom callers)
//   - [compress.Module] (compression registry and default codecs)
//   - [compressstream.Module] (streaming compression registry and default codecs)
//   - [encoding.Module] (encoding registry and default encoders)
//   - [github.com/alexfalkowski/go-service/v4/encoding/stream.Module] (streaming encoding registry and default streaming encoders/decoders)
//   - [crypto.Module] (crypto primitives and helpers)
//   - [bytes.Module], [time.Module], [otlp.Module], [token.Module] (time providers/utilities, plus the `config_size`,
//     `duration_second_precision`, `otlp_cadence`, `otlp_batch_config`, and `opaque_registry` validation rules consumed
//     by [config.Module])
//   - [sync.Module] (shared buffer pool wiring)
//   - [id.Module] (ID generator implementations and selection)
//
// Library does not wire config decoding, transports, servers, or request handling; it is intended to
// be a common foundation that both the [Server] and [Client] bundles build upon.
var Library = signal.Module(
	env.Module,
	compress.Module,
	encoding.Module,
	crypto.Module,
	bytes.Module,
	time.Module,
	otlp.Module,
	token.Module,
	sync.Module,
	id.Module,
)

// Server provides the standard go-signal module composition for a go-service server.
//
// It builds on [Library] and adds server-oriented wiring commonly needed by services:
//   - [config.Module] (config decoding + validation + common sub-config projections)
//   - [telemetry.Module] (logging/tracing/metrics wiring)
//   - [cache.Module] (cache drivers, cache facade, and package-level cache registration)
//   - [feature.Module] (OpenFeature client + optional provider registration)
//   - [sql.Module] (SQL database wiring; currently PostgreSQL)
//   - [limiter.Module] (rate limiter key map wiring; transport modules typically construct limiters)
//   - [transport.Module] (debug, HTTP and gRPC servers, transport health endpoint registration, CloudEvents
//     HTTP receiver hooks, and server lifecycle wiring)
//   - [health.Module] (shared go-health server/observer lifecycle used by transport health endpoints)
//
// Many of these subsystems are optional and are enabled/disabled by configuration (often via nil pointer
// sub-configs). This bundle wires constructors/registrations; runtime behavior depends on the config
// supplied to the graph.
//
// This is the primary entrypoint for server applications built from `go-service-template`.
var Server = signal.Module(
	Library,
	config.Module,
	telemetry.Module,
	cache.Module,
	feature.Module,
	sql.Module,
	limiter.Module,
	transport.Module,
	health.Module,
)

// Client provides the standard go-signal module composition for a go-service client.
//
// It builds on [Library] and adds client-oriented wiring commonly needed by client processes
// and batch jobs:
//   - [config.Module] (config decoding + validation + common sub-config projections)
//   - [telemetry.Module] (logging/tracing/metrics wiring)
//   - [cache.Module] (cache drivers/facade; optional by config)
//   - [content.Module] (shared REST and RPC codecs and response handling)
//   - [feature.Module] (OpenFeature client + optional provider registration)
//   - [hooks.Module] (shared Standard Webhooks constructor/generator helpers)
//   - [sql.Module] (SQL database wiring; currently PostgreSQL)
//   - [limiter.Module] (rate limiter key map wiring)
//
// Client registers the filesystem for outbound HTTP client TLS with
// [signal.BeforeRegister]. Use [Server] for applications that also serve
// HTTP or gRPC requests.
//
// This is the primary entrypoint for client-style applications built from `go-client-template`.
var Client = signal.Module(
	Library,
	config.Module,
	telemetry.Module,
	cache.Module,
	signal.BeforeRegister(http.Register),
	content.Module,
	feature.Module,
	hooks.Module,
	sql.Module,
	limiter.Module,
)
