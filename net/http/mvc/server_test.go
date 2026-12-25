package mvc_test

import (
	"log/slog"
	"mime/multipart"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/stretchr/testify/require"
)

func TestStaticPathValueRejectsTraversal(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
	})
	require.True(t, server.StaticPathValue("/{file...}", "file", "static"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/robots.txt", http.NoBody)
	handler, _ := mux.Handler(req)
	req.SetPathValue("file", "../views/hello.tmpl")
	ctx := status.WithRequestError(req.Context())
	req = req.WithContext(ctx)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	require.Equal(t, http.StatusBadRequest, res.Code)
	require.ErrorIs(t, status.RequestError(ctx), io.ErrInvalid)
}

func TestStaticPathValueSetsContentType(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"static/icon.svg": &fstest.MapFile{Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)},
		},
		Pool:   test.Pool,
		Layout: test.Layout,
	})
	require.True(t, server.StaticPathValue("/{file...}", "file", "static"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/icon.svg", http.NoBody)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "image/svg+xml", res.Header().Get(http.ContentTypeKey))
}

func TestStaticPathValueRejectsDirectory(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"static/assets": &fstest.MapFile{Mode: io.ModeDir},
		},
		Pool:   test.Pool,
		Layout: test.Layout,
	})
	require.True(t, server.StaticPathValue("/{file...}", "file", "static"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/assets", http.NoBody)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestStaticFileSetsContentType(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"static/icon.svg": &fstest.MapFile{Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)},
		},
		Pool:   test.Pool,
		Layout: test.Layout,
	})
	require.True(t, server.StaticFile("/icon.svg", "static/icon.svg"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/icon.svg", http.NoBody)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "image/svg+xml", res.Header().Get(http.ContentTypeKey))
}

func TestStaticFileRejectsDirectory(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"static/assets": &fstest.MapFile{Mode: io.ModeDir},
		},
		Pool:   test.Pool,
		Layout: test.Layout,
	})
	require.True(t, server.StaticFile("/assets", "static/assets"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/assets", http.NoBody)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestStaticFileRejectsPermissionDenied(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  permissionFileSystem{},
		Pool:        test.Pool,
		Layout:      test.Layout,
	})
	require.True(t, server.StaticFile("/asset", "asset.txt"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/asset", http.NoBody)
	ctx := status.WithRequestError(req.Context())
	req = req.WithContext(ctx)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusForbidden, res.Code)
	require.ErrorIs(t, status.RequestError(ctx), io.ErrPermission)
}

func TestStaticFileRecordsRequestErrorWhenStatFails(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  statErrorFileSystem{},
		Pool:        test.Pool,
		Layout:      test.Layout,
	})
	require.True(t, server.StaticFile("/asset", "asset.txt"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/asset", http.NoBody)
	ctx := status.WithRequestError(req.Context())
	req = req.WithContext(ctx)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusInternalServerError, res.Code)
	require.ErrorIs(t, status.RequestError(ctx), test.ErrFailed)
}

func TestStaticFileSetsCacheControl(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"static/asset.txt": &fstest.MapFile{Data: []byte("hello")},
		},
		Pool:   test.Pool,
		Layout: test.Layout,
	})
	require.True(t, server.StaticFile("/asset.txt", "static/asset.txt", mvc.WithStaticCacheControl("public, max-age=60")))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/asset.txt", http.NoBody)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "public, max-age=60", res.Header().Get(http.CacheControlKey))
	require.Empty(t, res.Header().Get(http.ETagKey))
	test.RequireResponseBody(t, res, "hello")
}

func TestStaticFileIgnoresConditionalRequestHeaders(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
	})
	require.True(t, server.StaticFile("/robots.txt", "static/robots.txt"))

	for _, tt := range []struct {
		headers map[string]string
		name    string
	}{
		{headers: map[string]string{http.IfNoneMatchKey: `W/"asset"`}, name: "none match"},
		{headers: map[string]string{http.IfModifiedSinceKey: "Sun, 06 Nov 1994 08:49:37 GMT"}, name: "modified since"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/robots.txt", http.NoBody)
			for key, value := range tt.headers {
				req.Header.Set(key, value)
			}
			res := httptest.NewRecorder()

			mux.ServeHTTP(res, req)

			require.Equal(t, http.StatusOK, res.Code)
			require.Empty(t, res.Header().Get(http.ETagKey))
			require.Empty(t, res.Header().Get(http.LastModifiedKey))
			test.RequireResponseBody(t, res, "User-agent: *\nAllow: /\n")
		})
	}
}

func TestStaticPathValueIgnoresConditionalRequestHeaders(t *testing.T) {
	for _, tt := range []struct {
		value  string
		header string
		name   string
		path   string
	}{
		{header: http.IfNoneMatchKey, name: "none match", path: "/asset.txt", value: `W/"asset"`},
		{header: http.IfModifiedSinceKey, name: "modified since", path: "/a,b.txt", value: "Sun, 06 Nov 1994 08:49:37 GMT"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			server := mvc.NewServer(mvc.ServerParams{
				Router:      newTestRouter(mux),
				FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
				FileSystem: fstest.MapFS{
					"static/asset.txt": &fstest.MapFile{Data: []byte("hello")},
					"static/a,b.txt":   &fstest.MapFile{Data: []byte("hello")},
				},
				Pool:   test.Pool,
				Layout: test.Layout,
			})
			require.True(t, server.StaticPathValue("/{file...}", "file", "static"))

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, http.NoBody)
			req.Header.Set(tt.header, tt.value)
			res := httptest.NewRecorder()

			mux.ServeHTTP(res, req)

			require.Equal(t, http.StatusOK, res.Code)
			require.Empty(t, res.Header().Get(http.ETagKey))
			require.Empty(t, res.Header().Get(http.LastModifiedKey))
			test.RequireResponseBody(t, res, "hello")
		})
	}
}

func TestViewRenderReturnsContextError(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
	})

	view := server.NewFullView("views/hello.tmpl")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := view.Render(ctx, &test.Model)

	require.ErrorIs(t, err, context.Canceled)
}

func TestViewRenderReturnsWriteError(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
	})

	view := server.NewFullView("views/hello.tmpl")
	ctx := meta.WithRequestResponse(t.Context(), nil, &test.ErrResponseWriter{})

	err := view.Render(ctx, &test.Model)

	require.ErrorIs(t, err, test.ErrFailed)
}

func TestNewViewUsesLayoutPathWhenBasenameCollides(t *testing.T) {
	for _, tt := range []struct {
		view func(*mvc.Server) *mvc.View
		name string
		want string
	}{
		{
			view: func(s *mvc.Server) *mvc.View { return s.NewFullView("pages/full.tmpl") },
			name: "full",
			want: "full layout full page",
		},
		{
			view: func(s *mvc.Server) *mvc.View { return s.NewPartialView("pages/partial.tmpl") },
			name: "partial",
			want: "partial layout partial page",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			server := mvc.NewServer(mvc.ServerParams{
				Router:      newTestRouter(mux),
				FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
				FileSystem: fstest.MapFS{
					"views/full.tmpl":    &fstest.MapFile{Data: []byte(`full layout {{ block "content" . }}default{{ end }}`)},
					"views/partial.tmpl": &fstest.MapFile{Data: []byte(`partial layout {{ block "content" . }}default{{ end }}`)},
					"pages/full.tmpl":    &fstest.MapFile{Data: []byte(`view-root{{ define "content" }}full page{{ end }}`)},
					"pages/partial.tmpl": &fstest.MapFile{Data: []byte(`view-root{{ define "content" }}partial page{{ end }}`)},
				},
				Pool:   test.Pool,
				Layout: mvc.NewLayout("views/full.tmpl", "views/partial.tmpl"),
			})

			res := httptest.NewRecorder()
			ctx := meta.WithRequestResponse(t.Context(), nil, res)

			err := tt.view(server).Render(ctx, &test.Model)

			require.NoError(t, err)
			test.RequireResponseBody(t, res, tt.want)
			require.Empty(t, res.Header().Get(http.ContentLanguageKey))
			require.Empty(t, res.Header().Values(http.VaryKey))
		})
	}
}

func TestNewViewPairWithAdditionalTemplates(t *testing.T) {
	server := mvc.NewServer(mvc.ServerParams{
		FileSystem: fstest.MapFS{
			"full.tmpl":    &fstest.MapFile{Data: []byte(`<main>{{template "partial.tmpl" .}}</main>{{define "card"}}Full layout card{{end}}`)},
			"partial.tmpl": &fstest.MapFile{Data: []byte(`{{block "content" .}}Empty{{end}}{{define "label"}}Task{{end}}`)},
			"card.tmpl":    &fstest.MapFile{Data: []byte(`{{define "card"}}{{template "label" .}}: {{.Model.Title}}{{end}}{{define "label"}}Item{{end}}`)},
			"list.tmpl":    &fstest.MapFile{Data: []byte(`{{define "content"}}{{template "card" .}}{{end}}`)},
		},
		Pool:   test.Pool,
		Layout: mvc.NewLayout("full.tmpl", "partial.tmpl", "card.tmpl", "partial.tmpl"),
	})

	full, partial := server.NewViewPair("list.tmpl")
	for _, tt := range []struct {
		view *mvc.View
		name string
		want string
	}{
		{full, "full", "<main>Task: My task list</main>"},
		{partial, "partial", "Task: My task list"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := httptest.NewRecorder()
			ctx := meta.WithRequestResponse(t.Context(), nil, res)

			require.NoError(t, tt.view.Render(ctx, &test.Model))
			require.Equal(t, tt.want, res.Body.String())
		})
	}
}

func TestNewFullViewRejectsMissingTemplates(t *testing.T) {
	for _, missing := range []string{"layout.tmpl", "card.tmpl", "page.tmpl"} {
		t.Run(missing, func(t *testing.T) {
			files := fstest.MapFS{"layout.tmpl": {}, "card.tmpl": {}, "page.tmpl": {}}
			delete(files, missing)
			server := mvc.NewServer(mvc.ServerParams{
				FileSystem: files,
				Layout:     mvc.NewLayout("layout.tmpl", "layout.tmpl", "card.tmpl"),
				Pool:       test.Pool,
			})
			require.PanicsWithError(t, "open "+missing+": file does not exist", func() {
				server.NewFullView("page.tmpl")
			})
		})
	}
}

func TestLayoutNamesFindsConfiguredLayouts(t *testing.T) {
	layout := mvc.NewLayout("views/full.tmpl", "views/partial.tmpl")

	require.Equal(t, "full.tmpl", layout.FullName())
	require.Equal(t, "partial.tmpl", layout.PartialName())
}

func TestRouteFailureRendersSafeDetailsAndRecordsRawError(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"views/full.tmpl":    &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/partial.tmpl": &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/error.tmpl": &fstest.MapFile{Data: []byte(`{{ define "content" }}{{ .Error.Code }} {{ .Error.Message }}` +
				` ({{ .Model.Code }} {{ .Model.Message }}) {{ index .Meta "mvcModelError" }}{{ end }}`)},
		},
		Pool:   test.Pool,
		Layout: mvc.NewLayout("views/full.tmpl", "views/partial.tmpl"),
	})

	view := server.NewFullView("views/error.tmpl")
	require.True(t, server.Error(http.StatusInternalServerError, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Code: http.StatusInternalServerError, Message: "try later"}
	}))
	handle := func(_ context.Context) (*mvc.View, *test.Page, error) {
		return nil, nil, io.ErrInvalid
	}
	require.True(t, server.Get("/hello", mvc.Action[test.Page]{
		Handle: handle,
		OnFailure: func(_ context.Context, failure mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
			require.Nil(t, failure.View)
			require.Nil(t, failure.Model)
			require.ErrorIs(t, failure.Err, io.ErrInvalid)
			return view, &mvc.Error[test.Page]{Code: http.StatusBadRequest, Message: "http: bad request"}
		},
	}, mvc.WithRouteCacheControl("no-store")))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hello", http.NoBody)
	req.Header.Set(http.AcceptKey, media.HTML)
	ctx := status.WithRequestError(req.Context())
	req = req.WithContext(ctx)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusBadRequest, res.Code)
	require.Equal(t, "no-store", res.Result().Header.Get(http.CacheControlKey))
	test.RequireResponseBodyContains(t, res, "400 http: bad request (400 http: bad request)")
	test.RequireResponseBodyNotContains(t, res, io.ErrInvalid.Error())
	require.ErrorIs(t, status.RequestError(ctx), io.ErrInvalid)

	for _, tt := range []struct {
		name      string
		onFailure mvc.FailureHandler[test.Page]
	}{
		{name: "omitted"},
		{name: "declined", onFailure: incompleteFailureHandler(view, nil)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := "/" + tt.name
			require.True(t, server.Get(path, mvc.Action[test.Page]{Handle: handle, OnFailure: tt.onFailure}))
			ctx := status.WithRequestError(t.Context())
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, http.NoBody)
			req.Header.Set(http.AcceptKey, media.HTML)
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, req)

			require.Equal(t, http.StatusInternalServerError, res.Code)
			require.Empty(t, res.Result().Header.Get(http.ContentLengthKey))
			test.RequireTrimmedResponseBody(t, res, "500 http: internal server error (500 try later)")
			require.ErrorIs(t, status.RequestError(ctx), io.ErrInvalid)
		})
	}
}

func TestRouteWritesStatusWhenRenderFails(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"views/full.tmpl":    &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/partial.tmpl": &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/bad.tmpl":     &fstest.MapFile{Data: []byte(`{{ define "content" }}hello {{ index .Model 0 }}{{ end }}`)},
		},
		Pool:   test.Pool,
		Layout: mvc.NewLayout("views/full.tmpl", "views/partial.tmpl"),
	})

	view := server.NewFullView("views/bad.tmpl")
	require.True(t, server.Get("/hello", mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return view, &test.Model, nil
		},
		OnFailure: func(context.Context, mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
			require.FailNow(t, "template execution failures should use the default render error response")
			return nil, nil
		},
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hello", http.NoBody)
	req.Header.Set(http.ContentTypeKey, media.HTML)
	ctx := status.WithRequestError(req.Context())
	req = req.WithContext(ctx)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusInternalServerError, res.Code)
	test.RequireEmptyResponseBody(t, res)
	require.Error(t, status.RequestError(ctx))
}

func TestRouteRenderErrorDoesNotUseErrorController(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"views/full.tmpl":    &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/partial.tmpl": &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/bad.tmpl":     &fstest.MapFile{Data: []byte(`{{ define "content" }}hello {{ index .Model 0 }}{{ end }}`)},
			"views/error.tmpl":   &fstest.MapFile{Data: []byte(`{{ define "content" }}error {{ .Error.Code }}{{ end }}`)},
		},
		Pool:   test.Pool,
		Layout: mvc.NewLayout("views/full.tmpl", "views/partial.tmpl"),
	})

	errorView := server.NewFullView("views/error.tmpl")
	require.True(t, server.Error(http.StatusInternalServerError, func(_ context.Context) (*mvc.View, *test.Page) {
		return errorView, nil
	}))
	view := server.NewFullView("views/bad.tmpl")
	require.True(t, server.Get("/hello", mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return view, &test.Model, nil
		},
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hello", http.NoBody)
	req.Header.Set(http.AcceptKey, media.HTML)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusInternalServerError, res.Code)
	test.RequireEmptyResponseBody(t, res)
	require.Equal(t, "text/html; charset=utf-8", res.Header().Get(http.ContentTypeKey))
}

func TestRouteErrorWritesRenderStatusWhenErrorViewFails(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"views/full.tmpl":    &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/partial.tmpl": &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/bad.tmpl":     &fstest.MapFile{Data: []byte(`{{ define "content" }}hello {{ index .Model 0 }}{{ end }}`)},
		},
		Pool:   test.Pool,
		Layout: mvc.NewLayout("views/full.tmpl", "views/partial.tmpl"),
	})

	view := server.NewFullView("views/bad.tmpl")
	require.True(t, server.Get("/hello", mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return nil, nil, status.BadRequestError(io.ErrInvalid)
		},
		OnFailure: func(ctx context.Context, _ mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
			meta.Response(ctx).Header().Set(http.ContentLengthKey, "42")
			return view, &mvc.Error[test.Page]{Code: http.StatusBadRequest}
		},
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hello", http.NoBody)
	req.Header.Set(http.ContentTypeKey, media.HTML)
	ctx := status.WithRequestError(req.Context())
	req = req.WithContext(ctx)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusInternalServerError, res.Code)
	test.RequireEmptyResponseBody(t, res)
	require.Empty(t, res.Header().Get(http.ContentLengthKey))
	require.ErrorIs(t, status.RequestError(ctx), io.ErrInvalid)
}

func TestErrorControllerFallback(t *testing.T) {
	server, _ := newLocalizedServer(t)
	view := server.NewFullView("views/localized_error.tmpl")
	broken := func(ctx context.Context) (*mvc.View, *mvc.Error[any]) {
		meta.Response(ctx).Header().Set(http.ContentLengthKey, "1")
		return view, &mvc.Error[any]{Code: http.StatusServiceUnavailable, Message: "missing"}
	}
	require.False(t, (&mvc.Server{}).Error(http.StatusServiceUnavailable, broken), "disabled MVC")
	require.False(t, server.Error(399, broken), "redirect")
	require.False(t, server.Error(600, broken), "invalid status")
	require.False(t, server.Error[any](http.StatusBadRequest, nil), "missing controller")
	require.True(t, server.Error(599, broken), "last server error code")
	require.True(t, server.Error(http.StatusServiceUnavailable, broken))
	require.True(t, server.Error(http.StatusBadRequest, func(context.Context) (*mvc.View, *test.Page) {
		return nil, nil
	}))
	require.True(t, server.Error(http.StatusInternalServerError, func(context.Context) (*mvc.View, *test.Page) {
		panic("controller failed")
	}))

	for _, tt := range []struct {
		name string
		code int
	}{
		{name: "missing translation", code: http.StatusServiceUnavailable},
		{name: "missing view", code: http.StatusBadRequest},
		{name: "controller panic", code: http.StatusInternalServerError},
		{name: "unregistered", code: http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := status.WithRequestError(t.Context())
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/error", http.NoBody)
			req.Header.Set(http.AcceptKey, media.HTML)
			res := httptest.NewRecorder()
			handler := server.ErrorHandler(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
				require.NoError(t, status.WriteError(req.Context(), res, status.SafeError(tt.code, test.ErrInvalid)))
			}))

			handler.ServeHTTP(res, req)

			require.Equal(t, tt.code, res.Code)
			require.Equal(t, "text/error; charset=utf-8", res.Result().Header.Get(http.ContentTypeKey))
			require.Empty(t, res.Result().Header.Get(http.ContentLengthKey))
			require.Empty(t, res.Result().Header.Get(http.ContentLanguageKey))
			test.RequireTrimmedResponseBody(t, res, status.DefaultMessage(tt.code))
			require.ErrorIs(t, status.RequestError(ctx), test.ErrInvalid)
			if tt.code == http.StatusInternalServerError {
				require.ErrorContains(t, status.RequestPanic(ctx), "controller failed")
			}
		})
	}
}

func TestErrorViewsPreserveUploadCleanup(t *testing.T) {
	server, mux := newLocalizedServer(t)
	view := server.NewPartialView("views/error.tmpl")
	require.True(t, server.Error(http.StatusNotFound, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Missing page"}
	}))
	uploads := make(chan *multipart.Form, 1)
	mux.HandleFunc("POST /upload", func(res http.ResponseWriter, req *http.Request) {
		if err := req.ParseMultipartForm(0); err != nil {
			res.WriteHeader(http.StatusBadRequest)
			return
		}
		uploads <- req.MultipartForm
		res.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(server.NewHandler(mux))
	t.Cleanup(srv.Close)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	file, err := writer.CreateFormFile("file", "data.txt")
	require.NoError(t, err)
	_, err = file.Write([]byte("stored on disk"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/upload", body)
	require.NoError(t, err)
	req.Header.Set(http.ContentTypeKey, writer.FormDataContentType())
	res, err := srv.Client().Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Equal(t, http.StatusNoContent, res.StatusCode)
	srv.Close()

	form := <-uploads
	t.Cleanup(func() { require.NoError(t, form.RemoveAll()) })
	upload, err := form.File["file"][0].Open()
	if err == nil {
		_ = upload.Close()
	}
	require.ErrorIs(t, err, io.ErrNotExist)
}

func TestNotFoundRendersRegisteredView(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"views/full.tmpl":    &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/partial.tmpl": &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/error.tmpl":   &fstest.MapFile{Data: []byte(`{{ define "content" }}{{ .Model.Code }} {{ .Model.Message }}{{ end }}`)},
		},
		Pool:   test.Pool,
		Layout: mvc.NewLayout("views/full.tmpl", "views/partial.tmpl"),
	})

	view := server.NewFullView("views/error.tmpl")
	require.True(t, server.Error(http.StatusNotFound, func(_ context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{
			Code:    http.StatusNotFound,
			Message: http.StatusText(http.StatusNotFound),
		}
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/missing", http.NoBody)
	req.Header.Set(http.AcceptKey, media.HTML)
	res := httptest.NewRecorder()

	server.NewHandler(mux).ServeHTTP(res, req)

	require.Equal(t, http.StatusNotFound, res.Code)
	require.Equal(t, "text/html; charset=utf-8", res.Header().Get(http.ContentTypeKey))
	test.RequireResponseBodyContains(t, res, "404 Not Found")

	ctx, cancel := context.WithCancel(status.WithRequestError(t.Context()))
	cancel()
	res = httptest.NewRecorder()
	res.Header().Set(http.ContentLengthKey, "42")
	server.NewHandler(mux).ServeHTTP(res, req.WithContext(ctx))

	require.Equal(t, http.StatusClientClosedRequest, res.Code)
	require.ErrorIs(t, status.RequestError(ctx), context.Canceled)
	test.RequireEmptyResponseBody(t, res)
	require.Empty(t, res.Header().Get(http.ContentLengthKey))
}

func TestNotFoundIncludesRequestMeta(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"views/full.tmpl":    &fstest.MapFile{Data: []byte(`full {{ block "content" . }}{{ end }}`)},
			"views/partial.tmpl": &fstest.MapFile{Data: []byte(`partial {{ block "content" . }}{{ end }}`)},
			"views/error.tmpl":   &fstest.MapFile{Data: []byte(`{{ define "content" }}{{ .Model.Method }} {{ .Model.Path }}{{ end }}`)},
		},
		Pool:   test.Pool,
		Layout: mvc.NewLayout("views/full.tmpl", "views/partial.tmpl"),
	})

	full, partial := server.NewViewPair("views/error.tmpl")
	require.True(t, server.Error(http.StatusNotFound, func(ctx context.Context) (*mvc.View, *requestModel) {
		req := meta.Request(ctx)
		model := &requestModel{
			Method: req.Method,
			Path:   req.URL.Path,
		}
		if mvc.IsPut(ctx) {
			return partial, model
		}
		return full, model
	}))

	handler := server.NewHandler(mux)
	for _, tt := range []struct {
		method string
		hx     string
		body   string
	}{
		{method: http.MethodGet, hx: "true", body: "full GET /missing"},
		{method: http.MethodPut, body: "partial PUT /missing"},
	} {
		t.Run(tt.method, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tt.method, "/missing", http.NoBody)
			req.Header.Set(http.AcceptKey, media.HTML)
			req.Header.Set(http.HXRequestKey, tt.hx)
			res := httptest.NewRecorder()

			handler.ServeHTTP(res, req)

			require.Equal(t, http.StatusNotFound, res.Code)
			test.RequireResponseBody(t, res, tt.body)
		})
	}
}

func TestNotFoundSelectsRegisteredController(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
	})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/missing", http.NoBody)
	res := httptest.NewRecorder()

	handler := server.NewHandler(mux)
	handler.ServeHTTP(res, req)

	require.Equal(t, http.StatusNotFound, res.Code)
	test.RequireResponseBodyContains(t, res, "404 page not found")

	view := server.NewFullView("views/error.tmpl")
	require.True(t, server.Error(http.StatusNotFound, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Missing page"}
	}))
	req.Header.Set(http.AcceptKey, media.HTML)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	require.Equal(t, http.StatusNotFound, res.Code)
	test.RequireResponseBodyContains(t, res, "Missing page")

	require.True(t, server.Error(http.StatusNotFound, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Custom route miss"}
	}))
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	require.Equal(t, http.StatusNotFound, res.Code)
	test.RequireResponseBodyContains(t, res, "Custom route miss")
}

func TestNotFoundNegotiatesErrorView(t *testing.T) {
	server, mux := newLocalizedServer(t)
	view := server.NewPartialView("views/error.tmpl")
	require.True(t, server.Error(http.StatusNotFound, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Missing page"}
	}))
	handler := server.NewHandler(mux)

	for _, tt := range []struct {
		name   string
		accept []string
		hx     string
		html   bool
	}{
		{name: "accepts html", accept: []string{media.HTML}, html: true},
		{name: "accepts htmx", accept: []string{"*/*"}, hx: "true", html: true},
		{name: "accepts mixed case", accept: []string{"TEXT/HTML; charset=utf-8"}, html: true},
		{name: "accepts later field", accept: []string{media.JSON, "text/plain, text/html"}, html: true},
		{name: "ignores non-htmx", accept: []string{"*/*"}, hx: "false"},
		{name: "ignores api", accept: []string{media.JSON}},
		{name: "ignores parameter", accept: []string{`application/json; profile="text/html"`}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/missing", http.NoBody)
			req.Header[http.AcceptKey] = tt.accept
			req.Header.Set(http.HXRequestKey, tt.hx)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)

			require.Equal(t, http.StatusNotFound, res.Code)
			header := res.Result().Header
			require.Contains(t, header.Values(http.VaryKey), http.AcceptKey)
			require.Contains(t, header.Values(http.VaryKey), http.HXRequestKey)
			if tt.html {
				require.Equal(t, "text/html; charset=utf-8", header.Get(http.ContentTypeKey))
				test.RequireResponseBodyContains(t, res, "Missing page")
			} else {
				require.Equal(t, "text/plain; charset=utf-8", header.Get(http.ContentTypeKey))
				test.RequireTrimmedResponseBody(t, res, "404 page not found")
			}
		})
	}
}

func TestNotFoundPreservesMuxResponseWhenViewMissing(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
	})

	require.True(t, server.Error(http.StatusNotFound, func(_ context.Context) (*mvc.View, *test.Page) {
		return nil, &test.Model
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/missing", http.NoBody)
	req.Header.Set(http.AcceptKey, media.HTML)
	ctx := status.WithRequestError(req.Context())
	req = req.WithContext(ctx)
	res := httptest.NewRecorder()

	server.NewHandler(mux).ServeHTTP(res, req)

	require.Equal(t, http.StatusNotFound, res.Code)
	test.RequireTrimmedResponseBody(t, res, "404 page not found")
	require.ErrorIs(t, status.RequestError(ctx), mvc.ErrMissingView)
}

func TestMethodNotAllowedSelectsRegisteredView(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem: fstest.MapFS{
			"views/full.tmpl":    &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/partial.tmpl": &fstest.MapFile{Data: []byte(`{{ block "content" . }}{{ end }}`)},
			"views/error.tmpl":   &fstest.MapFile{Data: []byte(`{{ define "content" }}custom {{ .Error.Code }} {{ .Model.Message }}{{ end }}`)},
			"views/hello.tmpl":   &fstest.MapFile{Data: []byte(`{{ define "content" }}hello{{ end }}`)},
		},
		Pool:   test.Pool,
		Layout: mvc.NewLayout("views/full.tmpl", "views/partial.tmpl"),
	})

	errorView := server.NewFullView("views/error.tmpl")
	require.True(t, server.Error(http.StatusNotFound, func(_ context.Context) (*mvc.View, *mvc.Error[any]) {
		return errorView, &mvc.Error[any]{Code: http.StatusNotFound}
	}))
	view := server.NewFullView("views/hello.tmpl")
	require.True(t, server.Get("/hello", mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return view, &test.Model, nil
		},
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hello", http.NoBody)
	req.Header.Set(http.AcceptKey, media.HTML)
	res := httptest.NewRecorder()

	handler := server.NewHandler(mux)
	handler.ServeHTTP(res, req)

	require.Equal(t, http.StatusMethodNotAllowed, res.Code)
	require.Equal(t, "GET, HEAD", res.Result().Header.Get("Allow"))
	test.RequireTrimmedResponseBody(t, res, "Method Not Allowed")

	require.True(t, server.Error(http.StatusMethodNotAllowed, func(ctx context.Context) (*mvc.View, *mvc.Error[any]) {
		return errorView, &mvc.Error[any]{Message: meta.Response(ctx).Header().Get("Allow")}
	}))
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	require.Equal(t, http.StatusMethodNotAllowed, res.Code)
	require.Equal(t, "GET, HEAD", res.Result().Header.Get("Allow"))
	test.RequireResponseBody(t, res, "custom 405 GET, HEAD")

	require.True(t, server.Error(http.StatusMethodNotAllowed, func(ctx context.Context) (*mvc.View, *test.Page) {
		meta.Response(ctx).Header().Del("Allow")
		return nil, nil
	}))
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	require.Equal(t, http.StatusMethodNotAllowed, res.Code)
	require.Equal(t, "GET, HEAD", res.Result().Header.Get("Allow"))
	require.Equal(t, "text/plain; charset=utf-8", res.Result().Header.Get(http.ContentTypeKey))
	test.RequireTrimmedResponseBody(t, res, "Method Not Allowed")
}

func TestStaticFileSetsContentLength(t *testing.T) {
	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.ErrFileSystem{},
		Pool:        test.Pool,
		Layout:      test.Layout,
	})

	require.True(t, server.StaticFile("/asset", "asset.txt"))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/asset", http.NoBody)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "6", res.Header().Get(http.ContentLengthKey))
	test.RequireResponseBody(t, res, "hello")
}

func TestGetAppliesRouteOptions(t *testing.T) {
	mux := http.NewServeMux()
	policy := http.NewRoutePolicy()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      http.NewRouter(mux, policy),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
	})

	view := server.NewFullView("views/hello.tmpl")
	const cacheControl = "private, max-age=60"
	action := mvc.Action[test.Page]{
		Handle: func(ctx context.Context) (*mvc.View, *test.Page, error) {
			require.Equal(t, cacheControl, meta.Response(ctx).Header().Get(http.CacheControlKey))
			return view, &test.Page{}, nil
		},
	}
	require.True(t, server.Get("/hello", action, mvc.WithRouteAuth(auth.JWT), mvc.WithRouteAuth(auth.None), mvc.WithRouteCacheControl(cacheControl)))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hello", http.NoBody)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	require.True(t, policy.IsUnauthenticated(req))
	require.False(t, policy.HasTokenRoutes())
	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, cacheControl, res.Result().Header.Get(http.CacheControlKey))
}

func TestStaticFileAppliesRouteOptions(t *testing.T) {
	mux := http.NewServeMux()
	policy := http.NewRoutePolicy()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      http.NewRouter(mux, policy),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
	})

	require.True(t, server.StaticFile("/robots.txt", "static/robots.txt", mvc.WithStaticAuth(auth.JWT), mvc.WithStaticAuth(auth.None)))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/robots.txt", http.NoBody)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	require.True(t, policy.IsUnauthenticated(req))
	require.False(t, policy.HasTokenRoutes())
}

type requestModel struct {
	Method string
	Path   string
}

func newTestRouter(mux *http.ServeMux) *http.Router {
	return http.NewRouter(mux, http.NewRoutePolicy())
}

type permissionFileSystem struct{}

func (permissionFileSystem) Open(string) (io.File, error) {
	return nil, io.ErrPermission
}

type statErrorFileSystem struct{}

func (statErrorFileSystem) Open(string) (io.File, error) {
	return &statErrorFile{}, nil
}

type statErrorFile struct{}

func (statErrorFile) Stat() (io.FileInfo, error) {
	return nil, test.ErrFailed
}

func (statErrorFile) Read([]byte) (int, error) {
	return 0, io.EOF
}

func (statErrorFile) Close() error {
	return nil
}
