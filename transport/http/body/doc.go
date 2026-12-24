// Package body limits incoming HTTP request bodies.
//
// Set transport.http.max_receive_size to cap request bodies before handlers decode them. The default is 4MB.
// The server rejects oversized or unreadable bodies. On bidirectional streams, the limit applies to each decoded value.
// The server still rejects an oversized declared Content-Length.
package body
