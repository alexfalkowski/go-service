package http

import (
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-sync"
)

// NewMuxErrorHandler offers mux-generated 404 and 405 responses to handleError.
// The mux headers, including Allow on 405, are available before handleError runs.
// Return true after writing a replacement or false to send the original status and body.
// Matched handlers write directly to the response. A nil callback returns mux unchanged.
func NewMuxErrorHandler(mux *ServeMux, pool *sync.BufferPool, handleError func(ResponseWriter, *Request, int) bool) Handler {
	if handleError == nil {
		return mux
	}

	return HandlerFunc(func(res ResponseWriter, req *Request) {
		handler, pattern := mux.Handler(req)
		if !strings.IsEmpty(pattern) {
			mux.ServeHTTP(res, req)
			return
		}

		buffer := pool.Get()
		defer pool.Put(buffer)
		response := &bufferedWriter{header: res.Header().Clone(), buffer: buffer}
		handler.ServeHTTP(response, req)
		response.copyHeader(res)

		switch response.code {
		case StatusNotFound, StatusMethodNotAllowed:
			if handleError(res, req, response.code) {
				return
			}
		}

		res.WriteHeader(response.code)
		_, _ = buffer.WriteTo(res)
	})
}
