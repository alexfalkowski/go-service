package mvc

import (
	"maps"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/media"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
)

const (
	checkRequestDeadline = true
	allowExpiredAction   = false
)

// ErrorHandler enables registered [Server.Error] views for [status.WriteError] calls
// inside next. The HTTP transport installs it around the middleware chain and mux.
func (s *Server) ErrorHandler(next http.Handler) http.Handler {
	if s == nil || !s.IsDefined() {
		return next
	}

	return &Handler{server: s, next: next}
}

// Handler makes registered MVC views available to status errors inside the wrapped handler.
type Handler struct {
	next   http.Handler
	server *Server
}

// ServeHTTP installs the error renderer only when the application has registered views.
func (h *Handler) ServeHTTP(res http.ResponseWriter, req *http.Request) {
	if len(h.server.errorControllers) == 0 {
		h.next.ServeHTTP(res, req)
		return
	}

	// ServeMux sets the pattern and path values on the request it receives.
	var request *http.Request
	ctx := status.WithErrorHandler(req.Context(), func(ctx context.Context, res http.ResponseWriter, code int) (bool, error) {
		// Middleware can reject a request before the body limit runs. Only a
		// handler that installed the routed request can supply its body.
		r := meta.Request(ctx)
		if r == nil {
			r = request.WithContext(ctx)
			r.Body, r.GetBody = http.NoBody, nil
		}
		return h.server.writeError(ctx, res, r, code, checkRequestDeadline)
	})
	request = req.WithContext(ctx)
	defer func() {
		// Preserve mux path values and multipart cleanup on the original request
		// while keeping the caller's context outside the renderer.
		*req = *request.WithContext(req.Context())
	}()
	h.next.ServeHTTP(res, request)
}

// NewHandler wraps mux with MVC error handling when MVC is defined.
//
// When MVC is not defined, it returns mux unchanged. Registered views can handle
// status errors from matched handlers and mux-generated 404 and 405 responses.
func (s *Server) NewHandler(mux *http.ServeMux) http.Handler {
	if !s.IsDefined() {
		return mux
	}

	return s.ErrorHandler(http.NewMuxErrorHandler(mux, s.pool, s.handleMuxError))
}

func (s *Server) handleMuxError(res http.ResponseWriter, req *http.Request, code int) bool {
	handled, _ := s.writeError(req.Context(), res, req, code, checkRequestDeadline)
	return handled
}

func (s *Server) writeError(ctx context.Context, res http.ResponseWriter, req *http.Request, code int, checkDeadline bool) (bool, error) {
	if s.errorControllers[code] == nil || !acceptsHTML(res, req) {
		return false, nil
	}

	ctx = meta.WithRequestResponse(ctx, req, res)
	buffer := s.pool.Get()
	defer s.pool.Put(buffer)

	// A failed controller or translation must not leave view headers on the fallback.
	header := res.Header()
	original := header.Clone()
	err := s.renderError(ctx, buffer, code, checkDeadline)
	var requestErr error
	if checkDeadline {
		requestErr = ctx.Err()
	}
	if err != nil || requestErr != nil {
		clear(header)
		maps.Copy(header, original)
		if s.catalog != nil {
			http.AddVary(header, http.AcceptLanguageKey)
		}
		if requestErr != nil {
			status.RecordError(ctx, requestErr)
			writeEmptyResponse(res, status.Code(requestErr))
			return true, nil
		}
		status.RecordError(ctx, err)
		return false, nil
	}

	header.Del(http.ContentLengthKey)
	header.Set(http.ContentTypeKey, htmlContentType)
	res.WriteHeader(code)
	_, err = buffer.WriteTo(res)
	return true, err
}

func acceptsHTML(res http.ResponseWriter, req *http.Request) bool {
	http.AddVary(res.Header(), http.AcceptKey, http.HXRequestKey)
	if http.IsHTMX(req) {
		return true
	}
	for _, value := range req.Header.Values(http.AcceptKey) {
		for _, item := range http.AcceptItems(value) {
			if typ, err := media.Parse(item); err == nil && typ.String() == media.HTML {
				return true
			}
		}
	}
	return false
}
