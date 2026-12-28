package config

import (
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/transport/access"
	"github.com/alexfalkowski/go-service/v4/transport/debug"
	"github.com/alexfalkowski/go-service/v4/transport/grpc"
	"github.com/alexfalkowski/go-service/v4/transport/hooks"
	"github.com/alexfalkowski/go-service/v4/transport/http"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
)

func transportConfigs(cfg *Config, fs *os.FS) (*debug.Config, *grpc.Config, *http.Config) {
	if !cfg.Transport.IsEnabled() {
		return nil, nil, nil
	}

	g := cfg.Transport.GRPC
	h := cfg.Transport.HTTP

	if g.IsEnabled() && g.Token.IsEnabled() && g.Token.Opaque.IsEnabled() {
		g.Token.Opaque.Tokens.MustSecrets(fs)
	}

	if h.IsEnabled() && h.Token.IsEnabled() && h.Token.Opaque.IsEnabled() {
		h.Token.Opaque.Tokens.MustSecrets(fs)
	}

	if h.IsEnabled() && h.Session.IsEnabled() {
		h.Session.Users.MustSecrets(fs)
	}

	return cfg.Transport.Debug, g, h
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

func sessionUsers(cfg *session.Config) user.Users {
	if cfg.IsEnabled() {
		return cfg.Users
	}
	return nil
}

func sessionStore(cfg *session.Config) *driver.Config {
	if cfg.IsEnabled() {
		return cfg.Store
	}
	return nil
}
