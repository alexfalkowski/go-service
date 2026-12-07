// Package s2 compresses and decompresses streams in the S2 framing format.
// Framed streams can contain repeated stream headers. An empty stream encodes
// to zero bytes. The byte-slice codec uses the S2 block format.
package s2
