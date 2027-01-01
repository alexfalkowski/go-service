package config

import (
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/alexfalkowski/go-service/v4/transport/debug"
	"github.com/alexfalkowski/go-service/v4/transport/grpc"
	"github.com/alexfalkowski/go-service/v4/transport/hooks"
	"github.com/alexfalkowski/go-service/v4/transport/http"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
)

func debugConfig(cfg *Config) *debug.Config {
	if cfg.Transport.IsEnabled() {
		return cfg.Transport.Debug
	}
	return nil
}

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

func hooksConfig(cfg *Config) *hooks.Config {
	if cfg.Transport.IsEnabled() {
		return cfg.Transport.Hooks
	}
	return nil
}

func sessionConfig(cfg *http.Config) *session.Config {
	if cfg.IsEnabled() {
		return cfg.Session
	}
	return nil
}

func userConfig(cfg *session.Config) *user.Config {
	if cfg.IsEnabled() {
		return &cfg.Users
	}
	return nil
}

func sessionStore(cfg *session.Config) *driver.Config {
	if cfg.IsEnabled() {
		return cfg.Store
	}
	return nil
}
