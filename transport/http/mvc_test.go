package http_test

import (
	"log/slog"
	"testing"

	"github.com/alexfalkowski/go-service/v3/config/options"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/media"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/runtime"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

func TestRouteRendersSuccessfulView(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldCompression(), test.WithWorldHTTP())

	full, _ := world.MVCServer.NewViewPair("views/hello.tmpl")

	action := mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return full, &test.Model, nil
		},
	}

	world.MVCServer.Delete("/hello", action)
	world.MVCServer.Get("/hello", action)
	world.MVCServer.Post("/hello", action)
	world.MVCServer.Put("/hello", action)
	world.MVCServer.Patch("/hello", action)

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.HTML)

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, header, http.NoBody)
	require.NoError(t, err)
	require.NotEmpty(t, body)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "text/html; charset=utf-8", res.Header.Get(http.ContentTypeKey))

	_, err = html.Parse(strings.NewReader(body))
	require.NoError(t, err)
}

func TestRoutePartialViewSuccess(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldCompression(), test.WithWorldHTTP())

	_, partial := world.MVCServer.NewViewPair("views/hello.tmpl")

	world.MVCServer.Get("/hello", mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return partial, &test.Model, nil
		},
	})

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.HTML)

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, header, http.NoBody)
	require.NoError(t, err)
	require.NotEmpty(t, body)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "text/html; charset=utf-8", res.Header.Get(http.ContentTypeKey))

	_, err = html.Parse(strings.NewReader(body))
	require.NoError(t, err)
}

func TestRouteRendersErrorView(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldRoundTripper(http.DefaultTransport), test.WithWorldHTTP())

	view := world.MVCServer.NewFullView("views/error.tmpl")
	world.MVCServer.Get("/hello", mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return nil, nil, test.ErrInternal
		},
		OnFailure: func(_ context.Context, failure mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
			code := status.Code(failure.Err)
			return view, &mvc.Error[test.Page]{Code: code, Message: status.DefaultMessage(code)}
		},
	})

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.HTML)

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, header, http.NoBody)
	require.NoError(t, err)
	require.NotEmpty(t, body)
	require.Equal(t, http.StatusInternalServerError, res.StatusCode)
	require.Equal(t, "text/html; charset=utf-8", res.Header.Get(http.ContentTypeKey))

	_, err = html.Parse(strings.NewReader(body))
	require.NoError(t, err)

	for _, tt := range []struct {
		name     string
		timeout  time.Duration
		options  options.Map
		wantPage bool
	}{
		{name: "default deadlines", wantPage: true},
		{name: "time to write after the request deadline", timeout: 50 * time.Millisecond, options: options.Map{"write_timeout": "1s"}, wantPage: true},
		{name: "explicit socket deadline", timeout: 50 * time.Millisecond, options: options.Map{"write_timeout": "50ms"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := test.NewInsecureTransportConfig()
			cfg.HTTP.Timeout, cfg.HTTP.Options = tt.timeout, tt.options
			world := test.NewWorld(t, test.WithWorldTransportConfig(cfg), test.WithWorldHTTP())
			view := world.MVCServer.NewFullView("views/error.tmpl")
			world.MVCServer.Get("/timeout", mvc.Action[test.Page]{
				Handle: func(ctx context.Context) (*mvc.View, *test.Page, error) {
					meta.Response(ctx).Header().Set(http.ContentLengthKey, "1")
					<-ctx.Done()
					return nil, nil, ctx.Err()
				},
				OnFailure: func(context.Context, mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
					return view, &mvc.Error[test.Page]{Code: http.StatusServiceUnavailable, Message: "http: service unavailable"}
				},
			})
			world.Start()

			res, body, err := world.GetBody(t.Context(), world.PathServerURL("http", "timeout"), http.Header{http.AcceptEncodingKey: {"identity"}})
			if !tt.wantPage {
				require.ErrorIs(t, err, io.EOF)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "HTTP/1.1", res.Proto)
			require.Equal(t, http.StatusServiceUnavailable, res.StatusCode)
			require.Contains(t, body, "<h1>")
			require.Contains(t, body, "http: service unavailable")
		})
	}
}

func TestRouteLogsFailureHandlerPanic(t *testing.T) {
	log, capture := newPanicTestLogger(t)
	filter := telemetry.NewRequestFilter()
	filter.Exclude(func(req telemetry.Request) bool { return req.Pattern == "GET /quiet" })
	world := test.NewWorld(t, test.WithWorldHTTP(), test.WithWorldLogger(log), test.WithWorldRequestFilter(filter))
	view := world.MVCServer.NewFullView("views/error.tmpl")
	require.True(t, world.MVCServer.Error(http.StatusInternalServerError, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Unable to load the page"}
	}))
	routes := []struct {
		path          string
		controllerErr error
		html          bool
	}{
		{path: "/page", controllerErr: test.ErrFailed, html: true},
		{path: "/quiet", controllerErr: test.ErrFailed},
		{path: "/recovered", controllerErr: runtime.ConvertRecover("controller failed")},
	}
	for _, route := range routes {
		world.MVCServer.Get(route.path, mvc.Action[test.Page]{
			Handle: func(context.Context) (*mvc.View, *test.Page, error) {
				return nil, nil, route.controllerErr
			},
			OnFailure: func(context.Context, mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
				panic("error handler failed")
			},
		})
	}
	world.Start()

	for _, route := range routes {
		t.Run(route.path, func(t *testing.T) {
			header := http.Header{}
			if route.html {
				header.Set(http.AcceptKey, media.HTML)
			}
			res, body, err := world.GetBody(t.Context(), world.PathServerURL("http", route.path), header)
			require.NoError(t, err)
			require.Equal(t, http.StatusInternalServerError, res.StatusCode)
			if route.html {
				require.Contains(t, body, "Unable to load the page")
				require.NotContains(t, body, "error handler failed")
			} else {
				require.Equal(t, "http: internal server error", body)
			}
			requirePanicLog(t, capture, "error handler failed", route.path)

			var accessErrors []error
			for _, record := range capture.Snapshot() {
				if record.Message == "http: get "+route.path {
					err, _ := record.Attrs["error"].Any().(error)
					accessErrors = append(accessErrors, err)
				}
			}
			if route.path == "/quiet" {
				require.Empty(t, accessErrors)
			} else {
				require.Len(t, accessErrors, 1)
				require.ErrorIs(t, accessErrors[0], route.controllerErr)
			}
		})
	}
}

func TestRouteRendersNotFoundView(t *testing.T) {
	world := test.NewWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())
	view := world.MVCServer.NewFullView("views/error.tmpl")
	require.True(t, world.MVCServer.Error(http.StatusNotFound, func(ctx context.Context) (*mvc.View, *mvc.Error[any]) {
		req := meta.Request(ctx)
		return view, &mvc.Error[any]{Message: "Missing page " + req.Pattern + " " + req.PathValue("id")}
	}))
	world.HandleRoute("GET /matched/{id}", http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		_ = status.WriteError(req.Context(), res, status.SafeError(http.StatusNotFound, test.ErrInvalid))
	}))
	world.Start()

	for path, message := range map[string]string{
		"missing":    "Missing page",
		"matched/42": "Missing page GET /matched/{id} 42",
	} {
		t.Run(path, func(t *testing.T) {
			header := http.Header{http.AcceptKey: {media.HTML}}
			res, body, err := world.GetBody(t.Context(), world.PathServerURL("http", path), header)
			require.NoError(t, err)
			require.Equal(t, http.StatusNotFound, res.StatusCode)
			require.Equal(t, "text/html; charset=utf-8", res.Header.Get(http.ContentTypeKey))
			require.Contains(t, body, message)
			require.NotContains(t, body, test.ErrInvalid.Error())

			_, err = html.Parse(strings.NewReader(body))
			require.NoError(t, err)
		})
	}
}

func TestRouteRendersMethodNotAllowedView(t *testing.T) {
	world := test.NewWorld(t, test.WithWorldHTTP())
	full, partial := world.MVCServer.NewViewPair("views/error.tmpl")
	require.True(t, world.MVCServer.Error(http.StatusMethodNotAllowed, func(ctx context.Context) (*mvc.View, *mvc.Error[any]) {
		model := &mvc.Error[any]{Message: "Choose another method"}
		if http.IsHTMX(meta.Request(ctx)) {
			return partial, model
		}
		return full, model
	}))
	for _, pattern := range []string{"GET /page", "PUT /page"} {
		world.HandleRoute(pattern, http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
			res.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = res.Write([]byte("handler response"))
		}))
	}
	world.Start()

	url := world.PathServerURL("http", "page")
	for _, tt := range []struct {
		name   string
		header http.Header
		html   bool
	}{
		{name: "browser", header: http.Header{http.AcceptKey: {media.HTML}}, html: true},
		{name: "fragment", header: http.Header{http.HXRequestKey: {"true"}}, html: true},
		{name: "api", header: http.Header{http.AcceptKey: {media.JSON}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, body, err := world.PostBody(t.Context(), url, tt.header, http.NoBody)
			require.NoError(t, err)
			require.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
			require.Equal(t, "GET, HEAD, PUT", res.Header.Get("Allow"))
			require.Contains(t, res.Header.Values(http.VaryKey), http.AcceptKey)
			require.Contains(t, res.Header.Values(http.VaryKey), http.HXRequestKey)
			if !tt.html {
				require.Equal(t, "text/plain; charset=utf-8", res.Header.Get(http.ContentTypeKey))
				require.Equal(t, "Method Not Allowed", body)
				return
			}
			require.Equal(t, "text/html; charset=utf-8", res.Header.Get(http.ContentTypeKey))
			require.Contains(t, body, "Choose another method")
			require.NotContains(t, body, "Method Not Allowed")
			if tt.name == "fragment" {
				require.NotContains(t, body, "<!DOCTYPE html>")
			} else {
				require.Contains(t, body, "<!DOCTYPE html>")
			}
		})
	}

	res, body, err := world.GetBody(t.Context(), url, http.Header{http.AcceptKey: {media.HTML}})
	require.NoError(t, err)
	require.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
	require.Equal(t, "handler response", body)
}

func TestNotFoundUsesContentFallbackWithoutHTMLAccept(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())

	view := world.MVCServer.NewFullView("views/error.tmpl")
	require.True(t, world.MVCServer.Error(http.StatusNotFound, func(_ context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Code: http.StatusNotFound, Message: http.StatusText(http.StatusNotFound)}
	}))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)

	url := world.PathServerURL("http", "missing")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, header, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, res.StatusCode)
	require.Equal(t, "text/error; charset=utf-8", res.Header.Get(http.ContentTypeKey))
	require.Equal(t, "http: not found", body)
}

func TestNotFoundHandlesHTMXRequest(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())

	view := world.MVCServer.NewPartialView("views/error.tmpl")
	require.True(t, world.MVCServer.Error(http.StatusNotFound, func(_ context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Code: http.StatusNotFound, Message: http.StatusText(http.StatusNotFound)}
	}))

	header := http.Header{}
	header.Set(http.AcceptKey, "*/*")
	header.Set(http.HXRequestKey, "true")
	header.Set(http.ContentTypeKey, media.HTML)

	url := world.PathServerURL("http", "missing")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, header, http.NoBody)
	require.NoError(t, err)
	require.NotEmpty(t, body)
	require.Equal(t, http.StatusNotFound, res.StatusCode)
	require.Equal(t, "text/html; charset=utf-8", res.Header.Get(http.ContentTypeKey))

	_, err = html.Parse(strings.NewReader(body))
	require.NoError(t, err)
}

func TestStaticFileRouteServesExistingFile(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())

	world.MVCServer.StaticFile("/robots.txt", "static/robots.txt")

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.Text)

	url := world.PathServerURL("http", "robots.txt")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, header, http.NoBody)
	require.NoError(t, err)
	require.NotEmpty(t, body)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "text/plain; charset=utf-8", res.Header.Get(http.ContentTypeKey))
}

func TestStaticFileRouteReportsMissingFile(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())

	world.MVCServer.StaticFile("/robots.txt", "static/bob.txt")

	header := http.Header{}
	url := world.PathServerURL("http", "robots.txt")

	res, _, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, header, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, res.StatusCode)
}

func TestStaticPathRouteServesExistingFile(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())

	world.MVCServer.StaticPathValue("/{file}", "file", "static")

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.Text)

	url := world.PathServerURL("http", "robots.txt")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, header, http.NoBody)
	require.NoError(t, err)
	require.NotEmpty(t, body)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "text/plain; charset=utf-8", res.Header.Get(http.ContentTypeKey))
}

func TestStaticPathRouteReportsMissingFile(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())

	world.MVCServer.StaticPathValue("/{file}", "file", "static")

	header := http.Header{}
	url := world.PathServerURL("http", "bob.txt")

	res, _, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, header, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, res.StatusCode)
}

func TestNewServerRejectsMissingViews(t *testing.T) {
	noFileSystem := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		Pool:        test.Pool,
		Layout:      test.Layout,
	})

	action := mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return nil, &test.Model, nil
		},
	}
	require.False(t, noFileSystem.Get("/hello", action))
	require.False(t, noFileSystem.Error(http.StatusNotFound, func(_ context.Context) (*mvc.View, *test.Page) {
		return nil, nil
	}))
	require.False(t, noFileSystem.StaticFile("/robots.txt", "static/robots.txt"))
	require.False(t, noFileSystem.StaticPathValue("/{file}", "file", "static"))

	noLayout := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
	})

	require.False(t, noLayout.Get("/hello", action))
	require.False(t, noLayout.Error(http.StatusNotFound, func(_ context.Context) (*mvc.View, *test.Page) {
		return nil, nil
	}))
	require.False(t, noLayout.StaticFile("/robots.txt", "static/robots.txt"))
	require.False(t, noLayout.StaticPathValue("/{file}", "file", "static"))
}

func newTestRouter() *http.Router {
	return http.NewRouter(http.NewServeMux(), http.NewRoutePolicy())
}
