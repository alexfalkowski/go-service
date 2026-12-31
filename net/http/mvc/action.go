package mvc

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/net/url"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// Delete registers an HTTP DELETE route for action.
func (s *Server) Delete[Model any](pattern string, action Action[Model], opts ...RouteOption) bool {
	return s.Route(strings.Join(strings.Space, http.MethodDelete, pattern), action, opts...)
}

// Get registers an HTTP GET route for action.
func (s *Server) Get[Model any](pattern string, action Action[Model], opts ...RouteOption) bool {
	return s.Route(strings.Join(strings.Space, http.MethodGet, pattern), action, opts...)
}

// Post registers an HTTP POST route for action.
func (s *Server) Post[Model any](pattern string, action Action[Model], opts ...RouteOption) bool {
	return s.Route(strings.Join(strings.Space, http.MethodPost, pattern), action, opts...)
}

// Put registers an HTTP PUT route for action.
func (s *Server) Put[Model any](pattern string, action Action[Model], opts ...RouteOption) bool {
	return s.Route(strings.Join(strings.Space, http.MethodPut, pattern), action, opts...)
}

// Patch registers an HTTP PATCH route for action.
func (s *Server) Patch[Model any](pattern string, action Action[Model], opts ...RouteOption) bool {
	return s.Route(strings.Join(strings.Space, http.MethodPatch, pattern), action, opts...)
}

// Redirect registers a GET route that sends an empty response with a fixed local
// destination and status 301, 302, 303, 307 or 308. Use "/{$}" to match only the root.
//
// It returns false without registering a route when MVC is undefined, the destination
// fails [url.IsLocalPath], the code is unsupported or opts includes [WithRouteRedirect].
// Use [WithRouteRedirect] on an action when a controller must run first.
func (s *Server) Redirect(pattern, destination string, code int, opts ...RouteOption) bool {
	options := s.routeOptions(opts...)
	if options == nil || options.redirect != nil || !url.IsLocalPath(destination) {
		return false
	}

	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		handler := func(res http.ResponseWriter, _ *http.Request) {
			writeRedirect(res, destination, code)
		}
		s.registerRoute(strings.Join(strings.Space, http.MethodGet, pattern), handler, options)
		return true
	default:
		return false
	}
}

// Route registers an MVC action for pattern and renders its response.
//
// It returns false without registering the action when MVC is undefined (see [Server.IsDefined])
// or the [WithRouteRedirect] destination fails [url.IsLocalPath].
// Options apply MVC route registration policy.
//
// The handler sets the response Content-Type to HTML and stores the request and response writer in the
// request context (via net/http/meta) before invoking the action.
//
// At render entry, an expired request supplies [context.DeadlineExceeded] to [Action.OnFailure].
// A controller error that already matches [context.DeadlineExceeded] is passed through with its wrapping.
// A canceled request receives an empty 499 response. Other failures invoke the handler once, when configured,
// with a [Failure] carrying the controller's view and model. If the handler declines, MVC tries the registered
// [Server.Error] view before writing an empty response with the status derived from the error.
//
// Controller errors and rendering failures are recorded as request-scoped operator diagnostics via
// [github.com/alexfalkowski/go-service/v4/net/http/status.RecordError], surfaced through the HTTP access log.
// The first error is retained. Use [Template.Error] for the client-facing details selected by the handler.
func (s *Server) Route[Model any](pattern string, action Action[Model], opts ...RouteOption) bool {
	options := s.routeOptions(opts...)
	if options == nil || (options.redirect != nil && !url.IsLocalPath(*options.redirect)) {
		return false
	}

	handler := func(res http.ResponseWriter, req *http.Request) {
		res.Header().Set(http.ContentTypeKey, htmlContentType)

		ctx := meta.WithRequestResponse(req.Context(), req, res)
		s.writeAction(ctx, res, action, options.redirect)
	}

	s.registerRoute(pattern, handler, options)
	return true
}

func (s *Server) registerRoute(pattern string, handler http.HandlerFunc, options *routeOptions) {
	s.router.HandleRoute(pattern, handler,
		http.WithRouteAuth(options.auth.Kind, options.auth.Permission),
		http.WithRouteCacheControl(options.cacheControl),
		http.WithRouteSessionRedirect(options.sessionRedirect),
	)
}

func (s *Server) writeAction[Model any](ctx context.Context, res http.ResponseWriter, action Action[Model], redirect *string) {
	view, model, err := action.Handle(ctx)
	status.RecordError(ctx, err)

	requestErr := ctx.Err()
	switch {
	case errors.Is(requestErr, context.DeadlineExceeded):
		status.RecordError(ctx, requestErr)
		if !errors.Is(err, context.DeadlineExceeded) {
			err = requestErr
		}
	case requestErr != nil:
		status.RecordError(ctx, requestErr)
		writeEmptyResponse(res, status.Code(requestErr))
		return
	}

	if err != nil {
		s.writeFailure(ctx, res, action, Failure[Model]{View: view, Model: model, Err: err})
		return
	}
	if redirect != nil {
		writeRedirect(res, *redirect, http.StatusSeeOther)
		return
	}
	writeView(ctx, res, view, &Template{Model: model}, http.StatusOK)
}

func (s *Server) writeFailure[Model any](ctx context.Context, res http.ResponseWriter, action Action[Model], failure Failure[Model]) {
	if action.OnFailure != nil {
		res.Header().Del(http.ContentLengthKey)
		if failureView, response := action.OnFailure(ctx, failure); failureView != nil && response != nil {
			template := &Template{
				Model: response,
				Error: &TemplateError{Code: response.Code, Message: response.Message},
			}
			if response.Model != nil {
				template.Model = response.Model
			}
			writeView(ctx, res, failureView, template, response.Code)
			return
		}
	}
	code := status.Code(failure.Err)
	if handled, _ := s.writeError(ctx, res, meta.Request(ctx), code, allowExpiredAction); !handled {
		writeEmptyResponse(res, code)
	}
}

func writeRedirect(res http.ResponseWriter, destination string, code int) {
	res.Header().Set(http.LocationKey, destination)
	writeEmptyResponse(res, code)
}

// The action already checked cancellation and selected its failure at render entry.
func allowExpiredAction() error {
	return nil
}
