package mvc_test

import (
	"log/slog"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/i18n"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/http"
	httpmeta "github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/language"
)

const (
	errorReasonHeader     = "X-Error-Reason"
	successLocationHeader = "X-Success-Location"
)

func TestRouteLocalizesViews(t *testing.T) {
	t.Parallel()

	server, mux := newLocalizedServer(t)
	full, partial := server.NewViewPair("views/localized.tmpl")
	for path, view := range map[string]*mvc.View{"/full": full, "/partial": partial} {
		require.True(t, server.Get(path, mvc.Action[localizedPage]{
			Handle: func(_ context.Context) (*mvc.View, *localizedPage, error) {
				return view, &localizedPage{Name: "<b>Alex</b>", Count: 2}, nil
			},
		}))
	}

	for _, tt := range []struct {
		name             string
		accept           string
		preference       string
		language         string
		title            string
		greeting         string
		tasks            string
		additionalAccept []string
	}{
		{name: "default", language: "en", title: "My task list", greeting: "Hello", tasks: "2 tasks"},
		{name: "German", accept: "de", language: "de", title: "Meine Aufgabenliste", greeting: "Hallo", tasks: "2 Aufgaben"},
		{name: "regional", accept: "de-CH", language: "de", title: "Meine Aufgabenliste", greeting: "Hallo", tasks: "2 Aufgaben"},
		{name: "weighted", accept: "en;q=0.2, de;q=0.9", language: "de", title: "Meine Aufgabenliste", greeting: "Hallo", tasks: "2 Aufgaben"},
		{
			name: "multiple fields", accept: "en;q=0.1", additionalAccept: []string{"de;q=1"},
			language: "de", title: "Meine Aufgabenliste", greeting: "Hallo", tasks: "2 Aufgaben",
		},
		{
			name: "multiple fields reversed", accept: "de;q=1", additionalAccept: []string{"en;q=0.1"},
			language: "de", title: "Meine Aufgabenliste", greeting: "Hallo", tasks: "2 Aufgaben",
		},
		{name: "unsupported", accept: "ja", language: "en", title: "My task list", greeting: "Hello", tasks: "2 tasks"},
		{name: "invalid", accept: "!", language: "en", title: "My task list", greeting: "Hello", tasks: "2 tasks"},
		{name: "override", accept: "de", preference: "en", language: "en", title: "My task list", greeting: "Hello", tasks: "2 tasks"},
		{name: "regional override", accept: "en", preference: "de-CH", language: "de", title: "Meine Aufgabenliste", greeting: "Hallo", tasks: "2 Aufgaben"},
		{
			name: "regional override with secondary match", accept: "en, de;q=0.5", preference: "de-CH",
			language: "de", title: "Meine Aufgabenliste", greeting: "Hallo", tasks: "2 Aufgaben",
		},
		{name: "unsupported override", accept: "de", preference: "ja", language: "de", title: "Meine Aufgabenliste", greeting: "Hallo", tasks: "2 Aufgaben"},
		{name: "invalid override", accept: "de", preference: "!", language: "de", title: "Meine Aufgabenliste", greeting: "Hallo", tasks: "2 Aufgaben"},
		{name: "excluded language", accept: "de;q=0, en", language: "en", title: "My task list", greeting: "Hello", tasks: "2 tasks"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, path := range []string{"/full", "/partial"} {
				ctx := mvc.WithLanguage(t.Context(), tt.preference)
				req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, http.NoBody)
				req.Header.Set(http.AcceptLanguageKey, tt.accept)
				for _, accept := range tt.additionalAccept {
					req.Header.Add(http.AcceptLanguageKey, accept)
				}
				res := httptest.NewRecorder()
				res.Header().Set(http.VaryKey, http.AcceptEncodingKey)

				mux.ServeHTTP(res, req)

				require.Equal(t, http.StatusOK, res.Code)
				require.Equal(t, tt.language, res.Header().Get(http.ContentLanguageKey))
				require.Equal(t, []string{http.AcceptEncodingKey, http.AcceptLanguageKey}, res.Header().Values(http.VaryKey))
				test.RequireResponseBodyContains(t, res, `lang="`+tt.language+`"`)
				test.RequireResponseBodyContains(t, res, tt.title)
				test.RequireResponseBodyContains(t, res, tt.greeting+", &lt;b&gt;Alex&lt;/b&gt;!")
				test.RequireResponseBodyContains(t, res, tt.tasks)
				test.RequireResponseBodyContains(t, res, "Available in English")
			}
		})
	}
}

func TestStatusErrorLocalizesView(t *testing.T) {
	server, mux := newLocalizedServer(t)
	view := server.NewPartialView("views/localized_error.tmpl")
	require.True(t, server.Error(http.StatusServiceUnavailable, func(ctx context.Context) (*mvc.View, *mvc.Error[any]) {
		httpmeta.Response(ctx).Header().Set(http.CacheControlKey, "no-store")
		return view, &mvc.Error[any]{Code: http.StatusServiceUnavailable, Message: "request_timed_out"}
	}))

	mux.HandleFunc("/error/{id}", func(res http.ResponseWriter, req *http.Request) {
		ctx := meta.WithAttributes(req.Context(), meta.WithRequestID(meta.String("error-request")))
		ctx = mvc.WithLanguage(ctx, "de")
		res.Header().Set(http.ContentLengthKey, "1")
		res.Header().Set(http.VaryKey, http.AcceptEncodingKey)
		require.NoError(t, status.WriteError(ctx, res, status.ServiceUnavailableError(test.ErrInvalid)))
	})
	ctx := status.WithRequestError(t.Context())
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/error/42", http.NoBody)
	req.Header.Set(http.AcceptKey, "text/html")
	req.Header.Set(http.AcceptLanguageKey, "en")
	res := httptest.NewRecorder()
	server.NewHandler(mux).ServeHTTP(res, req)

	require.Equal(t, "42", req.PathValue("id"))
	require.Same(t, ctx, req.Context())
	require.ErrorIs(t, status.RequestError(ctx), test.ErrInvalid)
	require.Equal(t, http.StatusServiceUnavailable, res.Code)
	header := res.Result().Header
	require.Empty(t, header.Get(http.ContentLengthKey))
	require.Equal(t, "no-store", header.Get(http.CacheControlKey))
	require.Equal(t, "de", header.Get(http.ContentLanguageKey))
	require.ElementsMatch(t, []string{http.AcceptEncodingKey, http.AcceptKey, http.HXRequestKey, http.AcceptLanguageKey}, header.Values(http.VaryKey))
	test.RequireResponseBodyContains(t, res, `<p data-request-id="error-request">503 Zeitlimit für Anfrage erreicht</p>`)
	test.RequireResponseBodyNotContains(t, res, test.ErrInvalid.Error())
}

func TestNotFoundFallbackVariesByLanguage(t *testing.T) {
	files := fstest.MapFS{
		"active.en.yaml": &fstest.MapFile{Data: []byte("missing: Page not found")},
		"active.de.yaml": &fstest.MapFile{Data: []byte("missing: Seite {{.Name}} fehlt")},
		"full.tmpl":      &fstest.MapFile{Data: []byte(`{{ .Localizer.Message "missing" .Model }}`)},
		"page.tmpl":      &fstest.MapFile{},
	}
	catalog, err := i18n.NewCatalog(language.English, files, "*.yaml")
	require.NoError(t, err)
	server := mvc.NewServer(mvc.ServerParams{
		FileSystem: files,
		Layout:     mvc.NewLayout("full.tmpl", "full.tmpl"),
		Pool:       test.Pool,
		Catalog:    catalog,
	})
	view := server.NewFullView("page.tmpl")
	require.True(t, server.Error(http.StatusNotFound, func(context.Context) (*mvc.View, *map[string]string) {
		return view, &map[string]string{}
	}))
	handler := server.NewHandler(http.NewServeMux())
	for lang, body := range map[string]string{"en": "Page not found", "de": "404 page not found"} {
		t.Run(lang, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/missing", http.NoBody)
			req.Header.Set(http.AcceptKey, "text/html")
			req.Header.Set(http.AcceptLanguageKey, lang)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)

			require.Equal(t, http.StatusNotFound, res.Code)
			test.RequireTrimmedResponseBody(t, res, body)
			header := res.Result().Header
			require.Contains(t, header.Values(http.VaryKey), http.AcceptLanguageKey)
			if lang == "de" {
				require.Empty(t, header.Get(http.ContentLanguageKey))
			}
		})
	}
}

func TestMuxErrorHonorsRequestDeadline(t *testing.T) {
	server, mux := newLocalizedServer(t)
	view := server.NewFullView("views/error.tmpl")
	for name, handler := range map[string]http.Handler{
		"standalone": server.NewHandler(mux),
		"transport":  server.ErrorHandler(http.NewMuxErrorHandler(mux, test.Pool, status.HandleMuxError)),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := status.WithRequestError(t.Context())
			deadline := &renderDeadlineContext{Context: ctx, done: make(chan struct{})}
			require.True(t, server.Error(http.StatusNotFound, func(context.Context) (*mvc.View, *mvc.Error[any]) {
				deadline.expire = true
				return view, &mvc.Error[any]{Message: "Missing page"}
			}))
			req := httptest.NewRequestWithContext(deadline, http.MethodGet, "/missing", http.NoBody)
			req.Header.Set(http.AcceptKey, "text/html")
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)

			require.Equal(t, http.StatusGatewayTimeout, res.Code)
			require.ErrorIs(t, status.RequestError(ctx), context.DeadlineExceeded)
			test.RequireEmptyResponseBody(t, res)

			canceled, cancel := context.WithCancel(status.WithRequestError(t.Context()))
			cancel()
			res = httptest.NewRecorder()
			handler.ServeHTTP(res, req.WithContext(canceled))
			require.Equal(t, http.StatusClientClosedRequest, res.Code)
			require.ErrorIs(t, status.RequestError(canceled), context.Canceled)
			test.RequireEmptyResponseBody(t, res)
		})
	}
}

func TestRouteLocalizesErrorViews(t *testing.T) {
	server, mux := newLocalizedServer(t)
	view := server.NewFullView("views/localized_error.tmpl")
	require.True(t, server.Get("/error", mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return nil, nil, test.ErrFailed
		},
		OnFailure: func(_ context.Context, failure mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
			require.ErrorIs(t, failure.Err, test.ErrFailed)
			return view, &mvc.Error[test.Page]{Code: http.StatusBadRequest, Message: "invalid request"}
		},
	}))
	require.True(t, server.Error(http.StatusNotFound, func(_ context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Code: http.StatusNotFound}
	}))

	for path, code := range map[string]int{"/error": http.StatusBadRequest, "/missing": http.StatusNotFound} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
			req.Header.Set(http.AcceptKey, "text/html")
			req.Header.Set(http.AcceptLanguageKey, "de")
			res := httptest.NewRecorder()

			server.NewHandler(mux).ServeHTTP(res, req)

			require.Equal(t, code, res.Code)
			require.Equal(t, "de", res.Header().Get(http.ContentLanguageKey))
			test.RequireResponseBodyContains(t, res, "Meine Aufgabenliste")
		})
	}

	t.Run("expired request deadline", func(t *testing.T) {
		controllerErr := status.ServiceUnavailableError(context.DeadlineExceeded)
		response := &mvc.Error[test.Page]{Code: http.StatusServiceUnavailable, Message: "request_timed_out"}
		handle := func(ctx context.Context) (*mvc.View, *test.Page, error) {
			require.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
			return nil, nil, controllerErr
		}
		require.True(t, server.Get("/timeout", mvc.Action[test.Page]{
			Handle: handle,
			OnFailure: func(_ context.Context, failure mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
				require.Same(t, controllerErr, failure.Err)
				return view, response
			},
		}))
		require.True(t, server.Get("/fallback", mvc.Action[test.Page]{Handle: handle}))
		require.True(t, server.Error(response.Code, func(ctx context.Context) (*mvc.View, *mvc.Error[test.Page]) {
			require.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
			return view, response
		}))

		ctx := meta.WithAttributes(t.Context(), meta.WithRequestID(meta.String("timeout-request")))
		ctx, cancel := context.WithTimeout(ctx, 0)
		defer cancel()
		for _, path := range []string{"/timeout", "/fallback"} {
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, http.NoBody)
			if path == "/fallback" {
				req.Header.Set(http.AcceptKey, "text/html")
			}
			req.Header.Set(http.AcceptLanguageKey, "de")
			res := httptest.NewRecorder()

			server.NewHandler(mux).ServeHTTP(res, req)

			require.Equal(t, http.StatusServiceUnavailable, res.Code)
			require.Equal(t, "de", res.Header().Get(http.ContentLanguageKey))
			test.RequireResponseBodyContains(t, res, "<h1>Meine Aufgabenliste</h1>")
			test.RequireResponseBodyContains(t, res, `<p data-request-id="timeout-request">503 Zeitlimit für Anfrage erreicht</p>`)
		}
	})
}

func TestRouteRendersPageOnDeadline(t *testing.T) {
	for _, tt := range []struct {
		name          string
		controllerErr error
		replacement   *test.Page
		wantTitle     string
		expire        bool
	}{
		{name: "reuse page on query deadline", controllerErr: context.DeadlineExceeded, wantTitle: "Filtered tasks"},
		{name: "reuse page on request deadline after success", expire: true, wantTitle: "Filtered tasks"},
		{name: "replace page on request deadline after success", expire: true, replacement: &test.Page{Title: "Search timed out"}, wantTitle: "Search timed out"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server, mux := newLocalizedServer(t)
			view := server.NewFullView("views/hello.tmpl")
			ctx := status.WithRequestError(t.Context())
			deadline := &renderDeadlineContext{Context: ctx, done: make(chan struct{})}
			page := &test.Page{Title: "Filtered tasks", Todos: []test.Todo{{Title: "Stale task"}}}
			calls := 0
			require.True(t, server.Get("/search", mvc.Action[test.Page]{
				Handle: func(ctx context.Context) (*mvc.View, *test.Page, error) {
					require.NoError(t, ctx.Err())
					deadline.expire = tt.expire
					return view, page, tt.controllerErr
				},
				OnFailure: func(_ context.Context, failure mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
					calls++
					require.Same(t, view, failure.View)
					require.Same(t, page, failure.Model)
					require.ErrorIs(t, failure.Err, context.DeadlineExceeded)
					model := tt.replacement
					if model == nil {
						model = failure.Model
						model.Todos = nil
					}
					return failure.View, &mvc.Error[test.Page]{Code: http.StatusServiceUnavailable, Message: "request_timed_out", Model: model}
				},
			}))

			req := httptest.NewRequestWithContext(deadline, http.MethodGet, "/search", http.NoBody)
			req.Header.Set(http.AcceptLanguageKey, "de")
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, req)

			require.Equal(t, 1, calls, "OnFailure should run once per failed request")
			require.Equal(t, http.StatusServiceUnavailable, res.Code)
			require.Equal(t, "de", res.Header().Get(http.ContentLanguageKey))
			require.ErrorIs(t, status.RequestError(ctx), context.DeadlineExceeded)
			test.RequireResponseBodyContains(t, res, "<!DOCTYPE html>")
			test.RequireResponseBodyContains(t, res, tt.wantTitle)
			test.RequireResponseBodyContains(t, res, "503 Zeitlimit für Anfrage erreicht")
			test.RequireResponseBodyNotContains(t, res, "Stale task")
		})
	}
}

func TestRouteHandlesDeadlineAtRenderEntry(t *testing.T) {
	server, mux := newLocalizedServer(t)
	full, partial := server.NewViewPair("views/localized_error.tmpl")
	success := server.NewFullView("views/hello.tmpl")
	timeoutError := &mvc.Error[test.Page]{Code: http.StatusServiceUnavailable, Message: "request_timed_out"}
	badRequest := status.BadRequestError(test.ErrFailed)
	for _, tt := range []struct {
		name          string
		controllerErr error
		onFailure     mvc.FailureHandler[test.Page]
		code          int
		expire        bool
	}{
		{
			name: "fragment-after-invalid-request", controllerErr: badRequest, expire: true,
			onFailure: timeoutFailureHandler(partial, timeoutError), code: http.StatusServiceUnavailable,
		},
		{name: "no-handler-after-success", code: http.StatusGatewayTimeout, expire: true},
		{name: "no-handler-after-invalid-request", controllerErr: badRequest, code: http.StatusGatewayTimeout, expire: true},
		{name: "handler-declines-invalid-request", controllerErr: badRequest, onFailure: timeoutFailureHandler(full, timeoutError), code: http.StatusBadRequest},
		{name: "handler-returns-only-view", controllerErr: badRequest, onFailure: incompleteFailureHandler(full, nil), code: http.StatusBadRequest},
		{name: "handler-returns-only-response", controllerErr: badRequest, onFailure: incompleteFailureHandler(nil, timeoutError), code: http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := status.WithRequestError(t.Context())
			deadline := &renderDeadlineContext{Context: ctx, done: make(chan struct{})}
			path := "/handoff/" + tt.name
			require.True(t, server.Get(path, mvc.Action[test.Page]{
				Handle: func(ctx context.Context) (*mvc.View, *test.Page, error) {
					require.NoError(t, ctx.Err())
					headers := httpmeta.Response(ctx).Header()
					headers.Set(successLocationHeader, "/next")
					headers.Set(http.ContentLengthKey, "1")
					deadline.expire = tt.expire
					return success, &test.Model, tt.controllerErr
				},
				OnFailure: tt.onFailure,
			}))

			req := httptest.NewRequestWithContext(deadline, http.MethodGet, path, http.NoBody)
			req.Header.Set(http.AcceptLanguageKey, "de")
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, req)

			require.Equal(t, tt.code, res.Code)
			require.Empty(t, res.Header().Get(http.ContentLengthKey))
			if tt.controllerErr != nil {
				require.ErrorIs(t, status.RequestError(ctx), tt.controllerErr)
			} else {
				require.ErrorIs(t, status.RequestError(ctx), context.DeadlineExceeded)
			}
			if tt.code != http.StatusServiceUnavailable {
				test.RequireEmptyResponseBody(t, res)
				require.Empty(t, res.Header().Get(errorReasonHeader))
				return
			}
			require.Equal(t, "timeout", res.Header().Get(errorReasonHeader))
			require.NotContains(t, res.Header(), successLocationHeader)
			require.Equal(t, "de", res.Header().Get(http.ContentLanguageKey))
			test.RequireResponseBodyContains(t, res, "503 Zeitlimit für Anfrage erreicht")
			test.RequireResponseBodyNotContains(t, res, "<!DOCTYPE html>")
		})
	}
}

func TestRouteSkipsFailureHandlerOnClientDisconnect(t *testing.T) {
	server, mux := newLocalizedServer(t)
	ctx, disconnect := context.WithCancel(t.Context())
	defer disconnect()
	require.True(t, server.Get("/disconnect", mvc.Action[test.Page]{
		Handle: func(ctx context.Context) (*mvc.View, *test.Page, error) {
			queryCtx, cancel := context.WithTimeout(ctx, 0)
			defer cancel()
			httpmeta.Response(ctx).Header().Set(http.ContentLengthKey, "42")
			require.ErrorIs(t, queryCtx.Err(), context.DeadlineExceeded)
			disconnect()
			return nil, nil, queryCtx.Err()
		},
		OnFailure: func(context.Context, mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
			require.FailNow(t, "client disconnect should bypass the failure handler")
			return nil, nil
		},
	}))
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/disconnect", http.NoBody)
	res := httptest.NewRecorder()

	server.NewHandler(mux).ServeHTTP(res, req)

	require.Equal(t, http.StatusClientClosedRequest, res.Code)
	require.Empty(t, res.Header().Get(http.ContentLengthKey))
	test.RequireEmptyResponseBody(t, res)
}

func TestRouteRejectsLocalizationErrors(t *testing.T) {
	catalog, err := i18n.NewCatalog(language.English, test.FileSystem, "locales/*.yaml")
	require.NoError(t, err)

	for _, tt := range []struct {
		name   string
		action string
	}{
		{name: "missing message", action: `{{ .Localizer.Text "missing" }}`},
		{name: "missing variable", action: `{{ .Localizer.Message "greeting" .Model }}`},
		{name: "fallback missing variable", action: `{{ .Localizer.Message "fallback_greeting" .Model }}`},
		{name: "invalid plural count", action: `{{ .Localizer.Plural "tasks" "invalid" nil }}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			server := mvc.NewServer(mvc.ServerParams{
				Router:      newTestRouter(mux),
				FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
				FileSystem: fstest.MapFS{
					"full.tmpl": &fstest.MapFile{Data: []byte("before " + tt.action)},
					"page.tmpl": &fstest.MapFile{Data: nil},
				},
				Pool:    test.Pool,
				Layout:  mvc.NewLayout("full.tmpl", "full.tmpl"),
				Catalog: catalog,
			})
			view := server.NewFullView("page.tmpl")
			require.True(t, server.Get("/hello", mvc.Action[map[string]string]{
				Handle: func(_ context.Context) (*mvc.View, *map[string]string, error) {
					return view, &map[string]string{}, nil
				},
			}))
			ctx := status.WithRequestError(t.Context())
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/hello", http.NoBody)
			req.Header.Set(http.AcceptLanguageKey, "de")
			res := httptest.NewRecorder()

			mux.ServeHTTP(res, req)

			require.Equal(t, http.StatusInternalServerError, res.Code)
			test.RequireEmptyResponseBody(t, res)
			require.Error(t, status.RequestError(ctx))
		})
	}
}

func TestViewRenderLocalizesWithoutRequest(t *testing.T) {
	catalog, err := i18n.NewCatalog(language.English, test.FileSystem, "locales/*.yaml")
	require.NoError(t, err)

	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(http.NewServeMux()),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
		Catalog:     catalog,
	})
	view := server.NewPartialView("views/localized.tmpl")
	res := httptest.NewRecorder()
	ctx := httpmeta.WithRequestResponse(mvc.WithLanguage(t.Context(), "de"), nil, res)

	err = view.Render(ctx, &localizedPage{Name: "Alex", Count: 1})

	require.NoError(t, err)
	require.Equal(t, "de", res.Header().Get(http.ContentLanguageKey))
	test.RequireResponseBodyContains(t, res, "1 Aufgabe")
}

type localizedPage struct {
	Name  string
	Count int
}

func timeoutFailureHandler(view *mvc.View, response *mvc.Error[test.Page]) mvc.FailureHandler[test.Page] {
	return func(ctx context.Context, failure mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
		if !errors.Is(failure.Err, context.DeadlineExceeded) {
			return nil, nil
		}
		headers := httpmeta.Response(ctx).Header()
		headers.Del(successLocationHeader)
		headers.Set(errorReasonHeader, "timeout")
		return view, response
	}
}

func incompleteFailureHandler(view *mvc.View, response *mvc.Error[test.Page]) mvc.FailureHandler[test.Page] {
	return func(ctx context.Context, _ mvc.Failure[test.Page]) (*mvc.View, *mvc.Error[test.Page]) {
		httpmeta.Response(ctx).Header().Set(http.ContentLengthKey, "42")
		return view, response
	}
}

func newLocalizedServer(t *testing.T) (*mvc.Server, *http.ServeMux) {
	t.Helper()

	catalog, err := i18n.NewCatalog(language.English, test.FileSystem, "locales/*.yaml")
	require.NoError(t, err)

	mux := http.NewServeMux()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(mux),
		FunctionMap: mvc.NewFunctionMap(mvc.FunctionMapParams{Logger: slog.Default()}),
		FileSystem:  test.FileSystem,
		Pool:        test.Pool,
		Layout:      test.Layout,
		Catalog:     catalog,
	})
	return server, mux
}

type renderDeadlineContext struct {
	context.Context
	done   chan struct{}
	expire bool
}

// Done closes when Err first observes the armed deadline.
func (c *renderDeadlineContext) Done() <-chan struct{} {
	return c.done
}

// Err expires the request on the first observation after the controller arms it.
func (c *renderDeadlineContext) Err() error {
	if c.expire {
		close(c.done)
		c.expire = false
	}
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return c.Context.Err()
	}
}
