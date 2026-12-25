package transport

import (
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/alexfalkowski/go-service/v4/transport/debug"
	"github.com/alexfalkowski/go-service/v4/transport/grpc"
	"github.com/alexfalkowski/go-service/v4/transport/hooks"
	"github.com/alexfalkowski/go-service/v4/transport/http"
)

// Config configures server listeners, access control and shared webhook settings.
//
// Each listener is optional. Omit its block to disable it. Client construction
// uses explicit options and [github.com/alexfalkowski/go-service/v4/config/client.Config].
//
// The struct tags are compatible with the repository's config decoder (YAML/JSON/TOML).
type Config struct {
	// Access configures shared authorization policy for HTTP and gRPC.
	//
	// When nil, token-protected HTTP routes deny access. When configured, the same controller is injected into
	// HTTP and gRPC server middleware/interceptors, and policies distinguish protocols through
	// meta.TransportServiceMethod values such as "http:GET /users/{id}" or
	// "grpc:/package.Service/Method".
	Access *access.Config `yaml:"access,omitempty" json:"access,omitempty" toml:"access,omitempty"`

	// Debug configures the separate HTTP listener for diagnostic endpoints.
	Debug *debug.Config `yaml:"debug,omitempty" json:"debug,omitempty" toml:"debug,omitempty"`

	// GRPC configures the gRPC server transport stack.
	//
	// When nil, gRPC transport wiring is effectively
	// turned off and constructors such as [github.com/alexfalkowski/go-service/v4/transport/grpc.NewServer] typically return nil.
	GRPC *grpc.Config `yaml:"grpc,omitempty" json:"grpc,omitempty" toml:"grpc,omitempty"`

	// Hooks configures Standard Webhooks signing and verification for clients and servers.
	// Clients can sign requests without enabling an HTTP listener.
	Hooks *hooks.Config `yaml:"hooks,omitempty" json:"hooks,omitempty" toml:"hooks,omitempty"`

	// HTTP configures the HTTP server transport stack.
	//
	// When nil, HTTP transport wiring is effectively
	// turned off and constructors such as [github.com/alexfalkowski/go-service/v4/transport/http.NewServer] typically return nil.
	HTTP *http.Config `yaml:"http,omitempty" json:"http,omitempty" toml:"http,omitempty"`
}

// IsEnabled reports whether transport configuration is present.
//
// This is a nil-safe convenience used by callers that treat an omitted transport config as "disabled".
// Note that this method only checks that the top-level transport config is non-nil; individual transports
// (debug, HTTP and gRPC) each have their own optional configuration.
func (c *Config) IsEnabled() bool {
	return c != nil
}
