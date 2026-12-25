// Package server manages the HTTP listener and server lifecycle.
//
// Set transport.http.address to a network address such as tcp://:8080 or a raw address such as :8080, which uses TCP.
// Configure transport.http.tls to serve HTTPS. Without TLS the listener serves plain HTTP.
//
// [github.com/alexfalkowski/go-service/v4/module.Server] starts the listener and shuts it down with the application.
// An unexpected serve error triggers application shutdown.
package server
