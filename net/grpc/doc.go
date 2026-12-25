// Package grpc provides the go-service gRPC import path.
//
// Request [ServiceRegistrar] in your registration function and pass it to the generated registration function for your service.
// Use [ParseServiceMethod] to split a full method name into its service and method.
//
// # Server configuration
//
// Set keepalive and connection options under transport.grpc.options. The following durations default to [github.com/alexfalkowski/go-service/v4/time.DefaultTimeout].
//
//   - keepalive_enforcement_policy_ping_min_time
//   - keepalive_max_connection_idle
//   - keepalive_ping_time
//   - keepalive_ping_timeout
//   - connection_timeout
//
// keepalive_max_connection_age and keepalive_max_connection_age_grace instead
// retain their upstream gRPC defaults when absent.
//
// You can also set these limits under transport.grpc.options:
//
//   - max_concurrent_streams: base-10 unsigned integer string; defaults to 64
//   - max_header_list_size: SI size string such as 16MB
//   - initial_window_size: SI size string such as 1MB
//   - initial_conn_window_size: SI size string such as 4MB
//   - max_send_msg_size: SI size string such as 16MB
//
// Set max_concurrent_streams to "0" to allow an unbounded number of streams on each connection.
// Set transport.grpc.timeout to bound unary handlers.
//
// # Server reflection
//
// The server enables reflection so tools such as grpcurl can discover services.
// To keep discovery internal, restrict access with bind addresses, client certificates, ingress rules, firewalls or service mesh policies.
package grpc
