package client_test

import (
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/alexfalkowski/go-service/v3/config/client"
	"github.com/alexfalkowski/go-service/v3/crypto/tls"
	"github.com/alexfalkowski/go-service/v3/crypto/tls/config"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/alexfalkowski/go-service/v3/token/opaque"
	"github.com/alexfalkowski/go-service/v3/transport/breaker"
	"github.com/stretchr/testify/require"
)

func TestConfigIsEnabledUnlessNil(t *testing.T) {
	require.False(t, (*client.Config)(nil).IsEnabled())
	require.True(t, (&client.Config{}).IsEnabled())
}

func TestConfigRejectsNegativeTimeout(t *testing.T) {
	cfg := &client.Config{Timeout: -time.Second}
	require.Error(t, test.Validator.Struct(cfg))
}

func TestOpaqueClientRequiresBearerSource(t *testing.T) {
	cfg := &client.Config{Token: &token.Config{Kind: "opaque", Opaque: &opaque.Config{Tokens: opaque.Tokens{}}}}
	require.Error(t, test.Validator.Struct(cfg))

	cfg.Token.Opaque.Bearer = "env:REPORTS_TOKEN"
	require.NoError(t, test.Validator.Struct(cfg))
}

func TestConfigRejectsNegativeBreakerDurations(t *testing.T) {
	breakerConfig := &breaker.Config{Interval: -time.Second}
	cfg := &client.Config{Breaker: breakerConfig}
	require.Error(t, test.Validator.Struct(cfg))

	breakerConfig = &breaker.Config{Timeout: -time.Second}
	cfg = &client.Config{Breaker: breakerConfig}
	require.Error(t, test.Validator.Struct(cfg))
}

func TestNewConfigLoadsMutuallyAuthenticatedTLS(t *testing.T) {
	tlsConfig, err := client.NewConfig(test.FS, test.NewTLSClientConfig())
	require.NoError(t, err)
	require.NotNil(t, tlsConfig)
	require.Equal(t, uint16(tls.VersionTLS12), tlsConfig.MinVersion)
	require.Len(t, tlsConfig.Certificates, 1)
	require.NotNil(t, tlsConfig.RootCAs)
	require.Equal(t, "localhost", tlsConfig.ServerName)

	data, err := test.FS.ReadSource(test.FilePath("certs/cert.pem"))
	require.NoError(t, err)

	block, _ := pem.Decode(data)
	require.NotNil(t, block)

	cert, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)

	_, err = cert.Verify(x509.VerifyOptions{DNSName: tlsConfig.ServerName, Roots: tlsConfig.RootCAs})
	require.NoError(t, err)
}

func TestNewConfigAcceptsOptionalTLSMaterial(t *testing.T) {
	tests := []struct {
		config       *config.Config
		name         string
		certificates int
		rootCAs      bool
		serverName   string
	}{
		{name: "nil"},
		{name: "empty", config: &config.Config{}},
		{
			name: "key pair only",
			config: &config.Config{
				Cert: test.FilePath("certs/client-cert.pem"),
				Key:  test.FilePath("certs/client-key.pem"),
			},
			certificates: 1,
		},
		{
			name:    "CA only",
			config:  &config.Config{CA: test.FilePath("certs/rootCA.pem")},
			rootCAs: true,
		},
		{
			name:       "server name only",
			config:     &config.Config{ServerName: "localhost"},
			serverName: "localhost",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tlsConfig, err := client.NewConfig(test.FS, tt.config)
			require.NoError(t, err)
			require.NotNil(t, tlsConfig)
			require.Equal(t, uint16(tls.VersionTLS12), tlsConfig.MinVersion)
			require.Len(t, tlsConfig.Certificates, tt.certificates)
			if tt.rootCAs {
				require.NotNil(t, tlsConfig.RootCAs)
			} else {
				require.Nil(t, tlsConfig.RootCAs)
			}
			require.Equal(t, tt.serverName, tlsConfig.ServerName)
		})
	}
}

func TestNewConfigRejectsInvalidKeyPair(t *testing.T) {
	_, err := client.NewConfig(test.FS, &config.Config{
		Cert: test.FilePath("certs/client-cert.pem"),
		Key:  test.FilePath("secrets/none"),
	})
	require.Error(t, err)
}

func TestNewConfigRejectsInvalidCA(t *testing.T) {
	_, err := client.NewConfig(test.FS, &config.Config{CA: "invalid ca"})
	require.Error(t, err)
	require.ErrorIs(t, err, config.ErrInvalidCA)
}
