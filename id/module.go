package id

import (
	"github.com/alexfalkowski/go-service/v4/id/ksuid"
	"github.com/alexfalkowski/go-service/v4/id/nanoid"
	"github.com/alexfalkowski/go-service/v4/id/ulid"
	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/id/xid"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module wires ID generation into [github.com/alexfalkowski/go-signal/v2].
//
// It provides constructors for the built-in generator implementations:
//   - *[ksuid.Generator] via [ksuid.NewGenerator] (kind "ksuid")
//   - *[nanoid.Generator] via [nanoid.NewGenerator] (kind "nanoid")
//   - *[ulid.Generator] via [ulid.NewGenerator] (kind "ulid")
//   - *[uuid.Generator] via [uuid.NewGenerator] (kind "uuid")
//   - *[xid.Generator] via [xid.NewGenerator] (kind "xid")
//
// It then constructs a generator registry (*[Map]) via [NewMap] and finally selects a concrete
// [Generator] via [NewGenerator] using [Config.Kind].
//
// Default behavior: when *[Config] is nil/disabled, [NewGenerator] returns the "uuid" generator so
// downstream consumers always have a usable ID source.
//
// The ULID generator requires [github.com/alexfalkowski/go-service/v4/crypto/rand.Reader]. Standard
// top-level wiring supplies that dependency through [github.com/alexfalkowski/go-service/v4/module.Library]
// via [github.com/alexfalkowski/go-service/v4/crypto.Module].
var Module = signal.Module(
	signal.Constructor(ksuid.NewGenerator),
	signal.Constructor(nanoid.NewGenerator),
	signal.Constructor(ulid.NewGenerator),
	signal.Constructor(uuid.NewGenerator),
	signal.Constructor(xid.NewGenerator),
	signal.Constructor(NewMap),
	signal.Constructor(NewGenerator),
)
