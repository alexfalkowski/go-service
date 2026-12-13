package http

import (
	"net"
	"net/http"

	"github.com/alexfalkowski/go-service/v3/crypto/tls"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewTransport constructs a [Transport] with go-service defaults and an optional TLS config.
//
// This helper is intended for services and clients that want consistent HTTP transport behavior without
// having to re-specify common timeouts and connection pool limits.
//
// Defaults applied:
//   - Proxy: [ProxyFromEnvironment]
//   - ForceAttemptHTTP2: true (enables HTTP/2 where supported by the server and TLS config)
//   - Dialer: 1m connect timeout, 30s TCP keepalive
//   - Connection pool limits: 100 max total idle, 100 max per host, 100 max conns per host
//   - Timeouts: 90s idle conn timeout, 10s TLS handshake timeout, 1s expect-continue timeout
//   - Protocols: set by [Protocols]
//
// TLS behavior:
//   - If cfg is non-nil, it is assigned to the transport's TLSClientConfig field.
//   - If cfg is nil, the standard library defaults apply.
func NewTransport(cfg *tls.Config) *Transport {
	dialer := &net.Dialer{Timeout: time.Minute.Duration(), KeepAlive: (30 * time.Second).Duration()}

	return &Transport{
		Proxy:                 ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       (90 * time.Second).Duration(),
		TLSHandshakeTimeout:   (10 * time.Second).Duration(),
		ExpectContinueTimeout: time.Second.Duration(),
		MaxConnsPerHost:       100,
		MaxIdleConnsPerHost:   100,
		TLSClientConfig:       cfg,
		Protocols:             Protocols(),
	}
}

// ProxyFromEnvironment wraps [net/http.ProxyFromEnvironment] for use as the Proxy field of a [Transport].
func ProxyFromEnvironment(req *Request) (*url.URL, error) {
	return http.ProxyFromEnvironment(req)
}

// ProxyURL wraps [net/http.ProxyURL] for use as the Proxy field of a [Transport].
func ProxyURL(fixedURL *url.URL) func(*Request) (*url.URL, error) {
	return http.ProxyURL(fixedURL)
}
