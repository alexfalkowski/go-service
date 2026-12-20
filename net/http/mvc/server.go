package mvc

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/i18n"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/media"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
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
	// It is typically constructed with [NewFunctionMap] to provide common template helpers.
	// When Assets is supplied, FunctionMap must be initialized. NewServer sets
	// assetURL and inlineCSS in this map during startup.
	// Give servers with different asset sets separate maps.
	FunctionMap FunctionMap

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

	// Assets enables assetURL and inlineCSS in views and mounts asset routes when MVC is defined.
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
// When Assets is supplied, NewServer installs assetURL and inlineCSS in FunctionMap
// and mounts the asset routes if MVC is defined.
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
		server.fmap["inlineCSS"] = params.Assets.inlineCSS

		if server.IsDefined() {
			server.registerAssets(params.Assets)
		}
	}

	return server
}

// Server registers MVC routes and renders views for an HTTP router.
type Server struct {
	router           *http.Router
	fmap             FunctionMap
	fileSystem       io.FS
	pool             *sync.BufferPool
	layout           *Layout
	catalog          *i18n.Catalog
	errorControllers map[int]errorController
}

// IsDefined reports whether MVC routing and rendering has been configured.
//
// MVC is considered defined only when a FileSystem is available and Layout is valid (non-nil with both
// layout template names set).
func (s *Server) IsDefined() bool {
	return s.fileSystem != nil && s.layout.IsValid()
}

// Error registers a controller for one HTTP status during startup. The last registration
// for a code wins. It returns false if MVC is disabled, code is outside 400–599 or controller is nil.
//
// The HTTP transport uses the controller for HTML and HTMX responses written by
// [github.com/alexfalkowski/go-service/v3/net/http/status.WriteError] and for mux-generated
// 404 and 405 responses. MVC actions use it when [Action.OnFailure] omits a response.
// The view receives the original status and a safe default message through [Template.Error],
// and the controller's model through [Template.Model].
func (s *Server) Error[Model any](code int, controller ErrorController[Model]) bool {
	if !s.IsDefined() || code < http.StatusBadRequest || code >= 600 || controller == nil {
		return false
	}

	if s.errorControllers == nil {
		s.errorControllers = make(map[int]errorController)
	}
	s.errorControllers[code] = func(ctx context.Context) (*View, any) {
		view, model := controller(ctx)
		return view, model
	}
	return true
}
