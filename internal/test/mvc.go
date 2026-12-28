package test

import (
	"embed"

	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
)

// Todo is the view model for a single todo item in the embedded MVC fixtures.
//
//nolint:godox
type Todo struct {
	Title string
	Done  bool
}

// Page is the top-level view model rendered by the embedded MVC fixtures.
type Page struct {
	Title string
	Todos []Todo
}

// FileSystem embeds the MVC templates and static assets used by tests.
//
//go:embed views/*.tmpl
//go:embed static/*.txt
//go:embed locales/*.yaml
var FileSystem embed.FS

// Layout is the shared MVC layout used when rendering the embedded templates.
var Layout = mvc.NewLayout("views/full.tmpl", "views/partial.tmpl")

// Model is the sample page rendered by MVC tests.
var Model = Page{
	Title: "My task list",
	Todos: []Todo{
		{Title: "Task 1", Done: false},
		{Title: "Task 2", Done: true},
		{Title: "Task 3", Done: true},
	},
}

// NewMVCServer builds a standalone MVC server using the shared test layout.
func NewMVCServer(files io.FS) (*mvc.Server, *http.ServeMux, *http.RoutePolicy) {
	router, mux, policy := NewHTTPRouter()
	log, _ := NewCaptureLogger()
	return newMVCServer(router, files, log), mux, policy
}

func newMVCServer(router *http.Router, files io.FS, log *logger.Logger) *mvc.Server {
	return mvc.NewServer(mvc.ServerParams{
		Router:      router,
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: log.GetLogger()}),
		FileSystem:  files,
		Pool:        Pool,
		Layout:      Layout,
	})
}
