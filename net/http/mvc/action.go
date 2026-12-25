package mvc

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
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

// Route registers an MVC action for pattern and renders its response.
//
// It returns false when MVC is not defined (see IsDefined).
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
	if !s.IsDefined() {
		return false
	}

	options := &routeOptions{}
	for _, opt := range opts {
		opt.apply(options)
	}

	handler := func(res http.ResponseWriter, req *http.Request) {
		header := res.Header()
		header.Set(http.ContentTypeKey, htmlContentType)
		if !strings.IsEmpty(options.cacheControl) {
			header.Set(http.CacheControlKey, options.cacheControl)
		}

		ctx := req.Context()
		ctx = meta.WithRequestResponse(ctx, req, res)

		view, model, err := action.Handle(ctx)
		s.writeAction(ctx, res, view, model, err, action.OnFailure)
	}

	s.router.HandleRoute(pattern, http.HandlerFunc(handler), http.WithRouteAuth(options.auth))
	return true
}

func (s *Server) writeAction[Model any](ctx context.Context, res http.ResponseWriter, view *View, model *Model, err error, onFailure FailureHandler[Model]) {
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

	if err == nil {
		writeView(ctx, res, view, &Template{Model: model}, http.StatusOK)
		return
	}

	if onFailure != nil {
		res.Header().Del(http.ContentLengthKey)
		failure := Failure[Model]{View: view, Model: model, Err: err}
		if failureView, response := onFailure(ctx, failure); failureView != nil && response != nil {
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
	code := status.Code(err)
	// The action already selected its failure at render entry, including a deadline.
	if handled, _ := s.writeError(ctx, res, meta.Request(ctx), code, allowExpiredAction); !handled {
		writeEmptyResponse(res, code)
	}
}
