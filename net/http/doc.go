// Package http provides HTTP routing, request helpers and aliases for standard library types.
//
// For raw HTTP handlers, request a *[Router] in your route registration function. Use [Router.HandleRoute] to register a method and path with its route options.
// Use [WithRouteAuth] to set the credential and permission for a protected route. REST, RPC and MVC use the same router.
//
// Configure socket timeouts under transport.http.options. The read_timeout, write_timeout, idle_timeout and read_header_timeout settings default to 30 seconds each.
// Set max_header_bytes with an SI size string. To tune HTTP/2, set http2_max_concurrent_streams, http2_max_receive_buffer_per_connection or http2_max_receive_buffer_per_stream.
package http
