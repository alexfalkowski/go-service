package test

import (
	"embed"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	"github.com/stretchr/testify/require"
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

// NewLoginWorld starts the MVC site with a login form and session-protected pages.
func NewLoginWorld(tb testing.TB, opts ...WorldOption) *World {
	tb.Helper()
	defaults := []WorldOption{WithWorldSession(NewSessionConfig(tb, "ttlcache")), WithWorldCacheConfig(nil)}
	world := NewWorld(tb, slices.Concat(defaults, opts)...)
	require.Nil(tb, world.Cache)
	world.HTTPClient.CheckRedirect = http.IgnoreRedirect

	server := world.MVCServer
	world.RegisterLogin()
	server.StaticFile("/robots.txt", "static/robots.txt", mvc.WithStaticAuth(auth.None))
	errorView := server.NewFullView("views/error.tmpl")
	for _, code := range []int{http.StatusBadRequest, http.StatusForbidden, http.StatusTooManyRequests} {
		server.Error(code, func(context.Context) (*mvc.View, *mvc.Error[any]) {
			return errorView, &mvc.Error[any]{Message: http.StatusText(code)}
		})
	}
	full, partial := server.NewViewPair("views/hello.tmpl")
	action := mvc.Action[Page]{Handle: func(ctx context.Context) (*mvc.View, *Page, error) {
		if http.IsHTMX(meta.Request(ctx)) {
			return partial, &Model, nil
		}
		return full, &Model, nil
	}}

	logs := []mvc.RouteOption{mvc.WithRouteAuth(auth.Session, "logs:view"), mvc.WithSessionRedirect("/login")}
	query := []mvc.RouteOption{mvc.WithRouteAuth(auth.Session, "logs:query"), mvc.WithSessionRedirect("/login")}
	server.Get("/logs", action, logs...)
	server.Put("/logs", action, query...)
	server.Get("/logs/activity", action, query...)
	server.Get("/account", action, mvc.WithRouteAuth(auth.Session, "account:view"), mvc.WithRouteCacheControl("private, no-cache"))
	server.Get("/invalid", action, mvc.WithRouteAuth(auth.Session, "invalid:view"), mvc.WithSessionRedirect("//example.org"))
	server.Get("/events", action, mvc.WithRouteAuth(auth.Session, "events:view"), mvc.WithSessionRedirect("/staff/sign-in"), mvc.WithRouteCacheControl("private, no-store"))
	server.Get("/reports", action, mvc.WithRouteAuth(auth.Session, "reports:view"), mvc.WithSessionRedirect("/staff/sign-in"), mvc.WithRouteCacheControl("private, max-age=60"))
	return world.Start()
}

// RegisterLogin registers the site's sign-in and logout routes when sessions are enabled.
func (w *World) RegisterLogin() {
	server, sessions := w.MVCServer, w.Sessions
	if sessions == nil {
		return
	}

	view := server.NewFullView("views/login.tmpl")
	type form struct {
		CSRF string
	}
	public := mvc.WithRouteAuth(auth.None)
	noStore := mvc.WithRouteCacheControl(http.CacheControlNoStore)
	signIn := mvc.Action[form]{
		Handle: func(ctx context.Context) (*mvc.View, *form, error) {
			proof, err := sessions.CSRF(meta.Response(ctx), meta.Request(ctx))
			return view, &form{CSRF: proof}, err
		},
	}
	server.Get("/login", signIn, public, noStore)
	server.Get("/staff/sign-in", signIn, public, noStore)
	server.Post("/login", mvc.Action[form]{
		Handle: func(ctx context.Context) (*mvc.View, *form, error) {
			req := meta.Request(ctx)
			if err := req.ParseForm(); err != nil {
				return nil, nil, status.BadRequestError(nil)
			}
			_, err := sessions.Login(meta.Response(ctx), req, req.PostForm.Get("name"), req.PostForm.Get("password"))
			return view, &form{CSRF: req.Header.Get("X-Csrf-Token")}, err
		},
		OnFailure: func(_ context.Context, failure mvc.Failure[form]) (*mvc.View, *mvc.Error[form]) {
			if !errors.Is(failure.Err, user.ErrInvalidCredentials) {
				return nil, nil
			}
			return failure.View, &mvc.Error[form]{Code: http.StatusUnauthorized, Message: "Invalid name or password", Model: failure.Model}
		},
	}, public, noStore, mvc.WithRouteRedirect("/logs"))
	server.Post("/logout", mvc.Action[any]{
		Handle: func(ctx context.Context) (*mvc.View, *any, error) {
			return nil, nil, sessions.Logout(meta.Response(ctx), meta.Request(ctx))
		},
	}, mvc.WithRouteAuth(auth.Session, "session:logout"), mvc.WithRouteRedirect("/login"))
}

// CSRFProof extracts a quoted CSRF token following prefix in a rendered page.
func CSRFProof(tb testing.TB, body, prefix string) string {
	tb.Helper()
	proof, _, ok := strings.Cut(strings.CutAfter(body, prefix), `"`)
	require.True(tb, ok)
	require.NotEmpty(tb, proof)
	return proof
}

// LoginForm loads the login form and returns its cookie and CSRF headers.
func (w *World) LoginForm(cookie string) http.Header {
	w.t.Helper()
	h := http.Header{http.AcceptKey: {media.HTML}, http.ContentTypeKey: {"application/x-www-form-urlencoded"}}
	if !strings.IsEmpty(cookie) {
		h.Set("Cookie", cookie)
	}
	res, body := SessionRequest(w.t, w, http.MethodGet, "login", h)
	require.Equal(w.t, http.StatusOK, res.StatusCode)
	require.Equal(w.t, http.CacheControlNoStore, res.Header.Get(http.CacheControlKey))
	require.Contains(w.t, body, `<form method="post" action="/login"`)
	require.NotContains(w.t, body, `name="csrf-token"`, "public login uses its own form model")
	h.Set("X-Csrf-Token", CSRFProof(w.t, body, `data-csrf="`))
	if strings.IsEmpty(cookie) {
		h.Set("Cookie", SessionCookie(w.t, res))
	}
	return h
}

// PostLogin submits the encoded login form with the supplied session headers.
func PostLogin(tb testing.TB, w *World, header http.Header, form string) (*http.Response, string) {
	tb.Helper()
	res, body, err := w.PostBody(tb.Context(), w.PathServerURL("https", "login"), header, strings.NewReader(form))
	require.NoError(tb, err)
	return res, body
}

// LoginMVC signs Alice in and checks that the site ignores external return URLs.
func (w *World) LoginMVC() http.Header {
	w.t.Helper()
	pre := w.LoginForm("")
	login := w.PathServerURL("https", "login") + "?return=https://example.org"
	res, body, err := w.PostBody(w.t.Context(), login, pre, strings.NewReader("name=alice&password=password&return=//example.org"))
	require.NoError(w.t, err)
	RequireSeeOther(w.t, res, body, "/logs")
	signedIn := w.LoginForm(SessionCookie(w.t, res))
	requireSessionRotation(w.t, pre, signedIn)
	return signedIn
}

// RequireSeeOther checks a non-cacheable redirect with an empty body.
func RequireSeeOther(tb testing.TB, res *http.Response, body, location string) {
	tb.Helper()
	require.Equal(tb, http.StatusSeeOther, res.StatusCode)
	require.Equal(tb, []string{location}, res.Header.Values(http.LocationKey))
	require.Empty(tb, res.Header.Get(http.HXRedirectKey))
	require.Empty(tb, body)
	require.Equal(tb, http.CacheControlNoStore, res.Header.Get(http.CacheControlKey))
}
