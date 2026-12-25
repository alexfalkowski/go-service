package transport

import (
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport/access"
)

// NewAccessController constructs the shared transport access controller.
//
// If access config is omitted, it returns (nil, nil). Token-protected HTTP routes then deny access.
// When configured, the returned controller is shared by the HTTP and gRPC server stacks.
func NewAccessController(cfg *access.Config, fs *os.FS) (access.Controller, error) {
	return access.NewController(cfg, fs)
}
