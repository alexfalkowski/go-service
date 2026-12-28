package session

import (
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module provides the local account verifier, dedicated session store and [Manager].
var Module = signal.Module(
	user.Module,
	signal.Constructor(driver.NewDriver, NewManager),
)
