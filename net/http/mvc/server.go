package mvc

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/i18n"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/media"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
	"github.com/go-sprout/sprout"
)

var htmlContentType = media.MustParse(media.HTML).WithUTF8()

// ServerParams defines dependencies used to construct a [Server].
//
// This package uses a single Server value to avoid threading commonly shared dependencies through
// every routing helper call. These dependencies are typically provided by DI wiring.
type ServerParams struct {
	signal.In

	// Router registers MVC routes (Route/Get/Post/etc.).
	Router *http.Router

	// FunctionMap is the template function map used when parsing templates.
	//
	// It is typically constructed via go-sprout and used to provide common template helpers.
	// When Assets is supplied, FunctionMap must be initialized. NewServer sets
	// assetURL in this map during startup.
	// Give servers with different asset sets separate maps.
	FunctionMap sprout.FunctionMap

	// FileSystem is the filesystem used to load template files and static files.
	//
	// It is optional: when nil, MVC is considered not defined and routing helpers return false.
	FileSystem io.FS `optional:"true"`

	// Pool is the shared buffer pool used to reduce allocations while rendering views and buffering static files.
	Pool *sync.BufferPool

	// Layout defines the base templates used to render full and partial views.
	//
	// It is optional: when nil or invalid (see Layout.IsValid), MVC is considered not defined and
	// routing helpers return false.
	Layout *Layout `optional:"true"`

	// Catalog enables request-localized messages in templates through .Localizer.
	// Applications provide a catalog during startup; omitting it leaves .Localizer nil.
	Catalog *i18n.Catalog `optional:"true"`

	// Assets enables assetURL in views and mounts asset routes when MVC is defined.
	// Applications optionally provide it during startup.
	Assets *Assets `optional:"true"`
}

// NewServer constructs a Server from params.
//
// NewServer is expected to be called during application startup (typically via dependency injection).
//
// Definition rules:
// MVC routing/rendering is considered "defined" only when both:
//   - FileSystem is non-nil, and
//   - Layout is valid (see [Layout.IsValid]).
//
// Pool must be non-nil. Standard go-service module wiring provides it from [sync.Module].
//
// When Assets is supplied, NewServer installs assetURL in FunctionMap and mounts the asset routes
// if MVC is defined.
//
// If MVC is not defined, routing helpers (Route/Get/Post/etc. and static helpers) return false and do not
// register handlers.
func NewServer(params ServerParams) *Server {
	server := &Server{
		router:     params.Router,
		fmap:       params.FunctionMap,
		fileSystem: params.FileSystem,
		pool:       params.Pool,
		layout:     params.Layout,
		catalog:    params.Catalog,
	}

	if params.Assets != nil {
		server.fmap["assetURL"] = params.Assets.assetURL

		if server.IsDefined() {
			server.registerAssets(params.Assets)
		}
	}

	return server
}

// Server registers MVC routes and renders views for an HTTP router.
type Server struct {
	router             *http.Router
	fmap               sprout.FunctionMap
	fileSystem         io.FS
	pool               *sync.BufferPool
	layout             *Layout
	catalog            *i18n.Catalog
	notFoundController func(ctx context.Context) (*View, any)
}

// IsDefined reports whether MVC routing and rendering has been configured.
//
// MVC is considered defined only when a FileSystem is available and Layout is valid (non-nil with both
// layout template names set).
func (s *Server) IsDefined() bool {
	return s.fileSystem != nil && s.layout.IsValid()
}

// NotFound registers controller as the MVC not-found renderer.
//
// It returns false when MVC is not defined (see IsDefined).
func (s *Server) NotFound[Model any](controller NotFoundController[Model]) bool {
	if !s.IsDefined() {
		return false
	}

	s.notFoundController = func(ctx context.Context) (*View, any) {
		view, model := controller(ctx)
		return view, model
	}
	return true
}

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
// with a [Failure] carrying the controller's view and model. If the handler declines, MVC writes an empty
// response with the status derived from the error. If template execution fails, MVC writes the render error status.
//
// Controller errors and rendering failures are recorded as request-scoped operator diagnostics via
// [github.com/alexfalkowski/go-service/v3/net/http/status.RecordError], surfaced through the HTTP access log.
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
		res.Header().Set(http.ContentTypeKey, htmlContentType)

		ctx := req.Context()
		ctx = meta.WithRequestResponse(ctx, req, res)

		view, model, err := action.Handle(ctx)
		s.writeAction(ctx, res, view, model, err, action.OnFailure)
	}

	s.router.HandleRoute(pattern, http.HandlerFunc(handler), options.httpOptions()...)
	return true
}

func (s *Server) writeAction[Model any](ctx context.Context, res http.ResponseWriter, view *View, model *Model, err error, onFailure FailureHandler[Model]) {
	status.RecordError(ctx, err)

	buffer := s.pool.Get()
	defer s.pool.Put(buffer)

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
		writeView(ctx, res, buffer, view, &Template{Model: model}, http.StatusOK)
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
			writeView(ctx, res, buffer, failureView, template, response.Code)
			return
		}
	}
	writeEmptyResponse(res, status.Code(err))
}

func (s *Server) writeNotFound(req *http.Request, res http.ResponseWriter) {
	err := status.Error(http.StatusNotFound, http.StatusText(http.StatusNotFound))
	res.Header().Set(http.ContentTypeKey, htmlContentType)
	ctx := req.Context()
	ctx = meta.WithRequestResponse(ctx, req, res)
	ctx = meta.WithAttributes(ctx, meta.NewPair("mvcModelError", meta.Error(err)))

	view, model := s.notFoundController(ctx)
	buffer := s.pool.Get()
	defer s.pool.Put(buffer)
	if err := ctx.Err(); view != nil && err != nil {
		status.RecordError(ctx, err)
		writeEmptyResponse(res, status.Code(err))
		return
	}
	writeView(ctx, res, buffer, view, &Template{Model: model}, http.StatusNotFound)
}
