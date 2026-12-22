package config

import (
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/token/access"
	"github.com/alexfalkowski/go-service/v3/transport/grpc"
	"github.com/alexfalkowski/go-service/v3/transport/http"
)

func transportConfigs(cfg *Config, fs *os.FS) (*grpc.Config, *http.Config) {
	if !cfg.Transport.IsEnabled() {
		return nil, nil
	}

	g := cfg.Transport.GRPC
	h := cfg.Transport.HTTP

	if g.IsEnabled() && g.Token.IsEnabled() && g.Token.Opaque.IsEnabled() {
		g.Token.Opaque.Tokens.MustSecrets(fs)
	}

	if h.IsEnabled() && h.Token.IsEnabled() && h.Token.Opaque.IsEnabled() {
		h.Token.Opaque.Tokens.MustSecrets(fs)
	}

	return g, h
}

func accessConfig(cfg *Config) *access.Config {
	if cfg.Transport.IsEnabled() {
		return cfg.Transport.Access
	}
	return nil
}
