// Package snappy compresses and decompresses streams in the Snappy framing
// format. Framed streams can contain repeated stream headers. An empty stream
// encodes to zero bytes. The byte-slice codec uses the Snappy block format.
package snappy
