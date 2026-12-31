package mvc

import (
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc/internal/static"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// StaticFile registers an HTTP GET route that serves the named file from the configured filesystem.
//
// It returns false when MVC is not defined (see IsDefined).
func (s *Server) StaticFile(pattern, name string, opts ...StaticOption) bool {
	if !s.IsDefined() {
		return false
	}

	options := options(opts...)
	handler := static.File(s.fileSystem, name)
	s.registerStatic(pattern, handler, options)
	return true
}

// StaticPathValue registers an HTTP GET route that serves a file chosen by a path value.
//
// The file name is built under prefix from a validated request path value. Invalid paths and
// traversal attempts are rejected with HTTP 400.
//
// It returns false when MVC is not defined (see IsDefined).
func (s *Server) StaticPathValue(pattern, value, prefix string, opts ...StaticOption) bool {
	if !s.IsDefined() {
		return false
	}

	options := options(opts...)
	handler := static.PathValue(s.fileSystem, value, prefix)
	s.registerStatic(pattern, handler, options)
	return true
}

func (s *Server) registerStatic(pattern string, handler http.HandlerFunc, options *staticOptions) {
	s.router.HandleRoute(strings.Join(strings.Space, http.MethodGet, pattern), handler,
		http.WithRouteAuth(options.auth.Kind, options.auth.Permission),
		http.WithRouteCacheControl(options.cacheControl),
	)
}
