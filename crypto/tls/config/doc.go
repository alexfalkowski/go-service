// Package config defines TLS settings for go-service servers and clients.
//
// Set cert and key to certificate and private key sources, such as file:/etc/tls/cert.pem and file:/etc/tls/key.pem.
// Configure transport.http.tls or transport.grpc.tls for a server. Setting ca on the server requires clients to present a certificate issued by a trusted CA.
// On a client, ca selects the trusted server authorities. Set server_name when the certificate's DNS name differs from the dial address.
package config
