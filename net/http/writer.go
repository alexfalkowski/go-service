package http

import (
	"maps"

	"github.com/alexfalkowski/go-service/v4/bytes"
)

// bufferedWriter holds a mux-generated response until the error handler selects a body.
type bufferedWriter struct {
	header Header
	buffer *bytes.Buffer
	code   int
}

func (w *bufferedWriter) Header() Header {
	return w.header
}

func (w *bufferedWriter) Write(p []byte) (int, error) {
	if w.code == 0 {
		w.WriteHeader(StatusOK)
	}

	return w.buffer.Write(p)
}

func (w *bufferedWriter) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
}

func (w *bufferedWriter) copyHeader(res ResponseWriter) {
	header := res.Header()
	clear(header)
	maps.Copy(header, w.header)
}
