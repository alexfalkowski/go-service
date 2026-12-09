package mvc

import (
	"html/template"
	"path"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/i18n"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/net/http"
	httpmeta "github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/runtime"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-sync"
)

// ErrMissingView is returned when MVC rendering is requested without a view.
var ErrMissingView = errors.New("mvc: missing view")

// NewLayout configures the full-page and partial layout files.
//
// Each view parses its layout first, any additional template files in the given
// order, and the view file last. This lets views override named template
// definitions from earlier files. All paths refer to the configured filesystem.
func NewLayout(full, partial string, templates ...string) *Layout {
	return &Layout{full: full, partial: partial, templates: slices.Clone(templates)}
}

// Layout defines the base templates used to render full and partial views.
type Layout struct {
	full      string
	partial   string
	templates []string
}

// Full returns the configured full layout template name/path.
func (l *Layout) Full() string {
	return l.full
}

// Partial returns the configured partial layout template name/path.
func (l *Layout) Partial() string {
	return l.partial
}

// FullName returns the base file name of the full layout template.
func (l *Layout) FullName() string {
	return l.name(l.full)
}

// PartialName returns the base file name of the partial layout template.
func (l *Layout) PartialName() string {
	return l.name(l.partial)
}

// IsValid reports whether l is non-nil and both layout template names are set.
//
// MVC is considered "defined" only when a filesystem is registered and the layout is valid.
func (l *Layout) IsValid() bool {
	if l == nil {
		return false
	}

	return !strings.IsEmpty(l.full) && !strings.IsEmpty(l.partial)
}

func (l *Layout) name(name string) string {
	return path.Base(name)
}

// NewViewPair returns a full and partial View pair for name.
//
// This is a convenience helper when a controller supports both full-page and partial rendering.
// Call it during startup or route registration so template read and parse failures fail fast.
func (s *Server) NewViewPair(name string) (*View, *View) {
	return s.NewFullView(name), s.NewPartialView(name)
}

// NewFullView constructs a view with the full-page layout and the templates configured by [NewLayout].
//
// Call it during startup or route registration so template read and parse failures fail fast.
// If MVC is not defined, or if template parsing fails (missing files, parse errors), this method will
// panic.
func (s *Server) NewFullView(name string) *View {
	return s.newView(s.layout.Full(), name)
}

// NewPartialView constructs a view with the partial layout and the templates configured by [NewLayout].
//
// Call it during startup or route registration so template read and parse failures fail fast.
// If MVC is not defined, or if template parsing fails (missing files, parse errors), this method will
// panic.
func (s *Server) NewPartialView(name string) *View {
	return s.newView(s.layout.Partial(), name)
}

func (s *Server) newView(layoutName, name string) *View {
	tmpl := template.New(layoutName).Funcs(s.fmap)
	s.parseTemplate(tmpl, layoutName)
	for _, file := range s.layout.templates {
		s.parseTemplate(tmpl, file)
	}
	s.parseTemplate(tmpl, name)

	return &View{name: layoutName, template: tmpl, pool: s.pool, catalog: s.catalog}
}

func (s *Server) parseTemplate(tmpl *template.Template, name string) {
	data, err := io.ReadFile(s.fileSystem, name)
	runtime.Must(err)

	// New with the layout's own name would detach the root used for rendering.
	if name != tmpl.Name() {
		tmpl = tmpl.New(name)
	}
	_, err = tmpl.Parse(string(data))
	runtime.Must(err)
}

// View renders an HTML template.
type View struct {
	template *template.Template
	pool     *sync.BufferPool
	catalog  *i18n.Catalog
	name     string
}

// Render executes the view template against a Template model and writes it to the HTTP response writer.
//
// Context requirements:
// Render expects the HTTP response writer to be present in ctx via net/http/meta.
// (Handlers created by this package's routing helpers populate that value before invoking controllers/views.)
//
// Render model:
// Render wraps the provided model in a Template which includes exported meta attributes under [Template.Meta].
// This allows templates to access request-scoped metadata (for example request_id) without controllers having
// to explicitly thread those values through the model.
// When a catalog is configured, Template.Localizer provides localized messages;
// see the package documentation for language selection and response headers.
//
// Error handling:
// Render renders into an internal buffer before writing to the response so template execution failures do not
// commit a partial response. If ctx is already canceled, Render returns the context error without executing the
// template. Otherwise, Render returns any template execution error or final response write error.
//
// Size limits:
// MVC does not enforce body size caps itself. In supported wiring, inbound request bodies are capped by the
// transport HTTP server before MVC handlers run, and outbound response bodies are capped by go-service HTTP
// clients when responses are read.
func (v *View) Render(ctx context.Context, model any) error {
	buffer := v.pool.Get()
	defer v.pool.Put(buffer)

	if err := v.render(ctx, buffer, model, nil); err != nil {
		return err
	}

	_, err := buffer.WriteTo(httpmeta.Response(ctx))
	return err
}

func (v *View) render(ctx context.Context, writer io.Writer, model any, controllerErr error) error {
	if err := ctx.Err(); err != nil {
		timeoutPage := errors.Is(err, context.DeadlineExceeded) && errors.Is(controllerErr, context.DeadlineExceeded)
		if !timeoutPage {
			return err
		}
	}

	template := &Template{
		Meta:      meta.Strings(ctx),
		Model:     model,
		Localizer: v.localizer(ctx),
	}

	return v.template.ExecuteTemplate(writer, v.name, template)
}

func (s *Server) writeView(ctx context.Context, res http.ResponseWriter, view *View, model any, code int, controllerErr error) {
	if err := s.renderView(ctx, res, view, model, code, controllerErr); err != nil {
		res.WriteHeader(status.Code(err))
	}
}

func (s *Server) renderView(ctx context.Context, res http.ResponseWriter, view *View, model any, code int, controllerErr error) error {
	if view == nil {
		status.RecordError(ctx, ErrMissingView)
		return ErrMissingView
	}

	buffer := s.pool.Get()
	defer s.pool.Put(buffer)

	if err := view.render(ctx, buffer, model, controllerErr); err != nil {
		status.RecordError(ctx, err)
		return err
	}

	writeBuffer(res, code, buffer)
	return nil
}

func writeBuffer(res http.ResponseWriter, code int, buffer *bytes.Buffer) {
	res.WriteHeader(code)
	_, _ = buffer.WriteTo(res)
}
