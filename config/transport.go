package config

import (
	"github.com/alexfalkowski/go-service/v3/token/access"
	"github.com/alexfalkowski/go-service/v3/token/opaque"
	"github.com/alexfalkowski/go-service/v3/transport/grpc"
	"github.com/alexfalkowski/go-service/v3/transport/http"
)

func grpcConfig(cfg *Config) *grpc.Config {
	if cfg.Transport.IsEnabled() {
		return cfg.Transport.GRPC
	}
	return nil
}

func httpConfig(cfg *Config) *http.Config {
	if cfg.Transport.IsEnabled() {
		return cfg.Transport.HTTP
	}
	return nil
}

func accessConfig(cfg *Config) *access.Config {
	if cfg.Transport.IsEnabled() {
		return cfg.Transport.Access
	}
	return nil
}

func opaqueConfig(cfg *Config) (*opaque.Config, error) {
	if !cfg.Transport.IsEnabled() || !cfg.Transport.Opaque.IsEnabled() {
		return nil, nil
	}

	c := cfg.Transport.Opaque
	if err := c.Tokens.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}
