package client

import (
	"github.com/alexfalkowski/go-service/v3/config/options"
	"github.com/alexfalkowski/go-service/v3/crypto/tls"
	tlsconfig "github.com/alexfalkowski/go-service/v3/crypto/tls/config"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/alexfalkowski/go-service/v3/transport/breaker"
	"github.com/alexfalkowski/go-service/v3/transport/limiter"
	"github.com/alexfalkowski/go-service/v3/transport/retry"
)

// Config configures client-side behavior shared across transports.
type Config struct {
	// Limiter configures client-side request limiting.
	Limiter *limiter.Config `yaml:"limiter,omitempty" json:"limiter,omitempty" toml:"limiter,omitempty"`

	// TLS configures client-side TLS settings (for example trusted roots, certs, and keys where applicable).
	TLS *tlsconfig.Config `yaml:"tls,omitempty" json:"tls,omitempty" toml:"tls,omitempty"`

	// Token configures client-side token handling. Opaque clients require a bearer source.
	Token *token.Config `yaml:"token,omitempty" json:"token,omitempty" toml:"token,omitempty" validate:"omitnil,excluded_if=Token.Kind opaque Token.Opaque.Bearer ''"`

	// Retry configures client-side retry behavior for outbound requests.
	Retry *retry.Config `yaml:"retry,omitempty" json:"retry,omitempty" toml:"retry,omitempty"`

	// Breaker configures client-side circuit breaker behavior for outbound requests.
	Breaker *breaker.Config `yaml:"breaker,omitempty" json:"breaker,omitempty" toml:"breaker,omitempty"`

	// Options provides client/transport-specific options as key-value pairs.
	Options options.Map `yaml:"options,omitempty" json:"options,omitempty" toml:"options,omitempty"`

	// Endpoint is the remote destination for the client. The consumer determines
	// the format, such as an HTTP base URL or a gRPC target.
	Endpoint string `yaml:"endpoint,omitempty" json:"endpoint,omitempty" toml:"endpoint,omitempty"`

	// Timeout is the client request timeout duration.
	//
	// In config files it is encoded as a Go duration string (for example "30s", "5m").
	//
	// Negative values are invalid.
	Timeout time.Duration `yaml:"timeout,omitempty" json:"timeout,omitempty" toml:"timeout,omitempty" validate:"gte=0"`
}

// IsEnabled reports whether client configuration is present.
func (c *Config) IsEnabled() bool {
	return c != nil
}

// NewConfig constructs a client-side runtime TLS config from cfg.
//
// If cfg is nil or empty, NewConfig returns a TLS 1.2-or-newer config without
// configured certificates, root CAs, or server name override.
//
// It uses CA as RootCAs and uses any configured certificate/key pair as the
// client certificate presented to servers that request one. If ServerName is
// configured, it is copied into the runtime TLS config for server certificate
// hostname verification.
func NewConfig(fs *os.FS, cfg *tlsconfig.Config) (*tls.Config, error) {
	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	if !cfg.IsEnabled() {
		return tlsConfig, nil
	}

	if cfg.HasKeyMaterial() {
		pair, err := tlsconfig.NewKeyPair(fs, cfg)
		if err != nil {
			return tlsConfig, err
		}

		tlsConfig.Certificates = []tls.Certificate{pair}
	}

	if cfg.HasCA() {
		pool, err := tlsconfig.NewCertPool(fs, cfg)
		if err != nil {
			return tlsConfig, err
		}

		tlsConfig.RootCAs = pool
	}

	tlsConfig.ServerName = cfg.ServerName

	return tlsConfig, nil
}
