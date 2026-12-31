package http_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/events"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	transportevents "github.com/alexfalkowski/go-service/v4/transport/http/events"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	"github.com/alexfalkowski/go-service/v4/transport/limiter"
	"github.com/stretchr/testify/require"
)

func TestSessionStorageAcrossRestarts(t *testing.T) {
	for _, tt := range []struct {
		kind         string
		afterRestart int
	}{
		{"ttlcache", http.StatusUnauthorized},
		{"redis", http.StatusOK},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			cfg := test.NewSessionConfig(t, tt.kind)
			var cookie http.Header
			// The subtest stops the first server before we start its replacement.
			t.Run("flush application cache", func(t *testing.T) {
				world := test.NewSessionWorld(t, cfg)
				cookie = world.Login()
				require.NoError(t, world.Flush(t.Context()))
				checkSession(t, world, cookie, http.StatusOK)
			})

			restarted := test.NewSessionWorld(t, cfg, test.WithWorldCacheConfig(nil))
			require.Nil(t, restarted.Cache)
			checkSession(t, restarted, cookie, tt.afterRestart)
			checkSession(t, restarted, restarted.Login(), http.StatusOK)
		})
	}
}

func TestRedisSessionAcrossServers(t *testing.T) {
	cfg := test.NewSessionConfig(t, "redis")
	first := test.NewSessionWorld(t, cfg, test.WithWorldCacheConfig(nil))
	second := test.NewSessionWorld(t, cfg, test.WithWorldCacheConfig(nil))

	preSession := first.SessionProof()
	checkSession(t, second, preSession, http.StatusUnauthorized)
	cookie := second.LoginWithProof(preSession)

	res, err := first.ResponseWithNoBody(t.Context(), first.PathServerURL("https", "login"), http.MethodPost, preSession)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode, "login must invalidate the pre-session cookie")

	for _, world := range []*test.World{first, second} {
		checkSession(t, world, cookie, http.StatusOK)
		res, body, err := world.ResponseWithBody(t.Context(), world.PathServerURL("https", "me"), http.MethodPut, cookie, http.NoBody)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, res.StatusCode)
		require.Equal(t, "user:alice", body)
	}
}

func TestRedisLogoutInvalidatesBothServers(t *testing.T) {
	cfg := test.NewSessionConfig(t, "redis")
	first := test.NewSessionWorld(t, cfg, test.WithWorldCacheConfig(nil))
	second := test.NewSessionWorld(t, cfg, test.WithWorldCacheConfig(nil))
	cookie := first.Login()

	// A concurrent read must never restore the logged-out session.
	var read *http.Response
	done := make(chan error, 1)
	header := cookie.Clone()
	go func() {
		var err error
		read, err = first.GetNoBody(t.Context(), first.PathServerURL("https", "me"), header)
		done <- err
	}()
	res, err := second.ResponseWithNoBody(t.Context(), second.PathServerURL("https", "logout"), http.MethodPost, cookie)
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, res.StatusCode)
	require.NoError(t, <-done)
	require.Contains(t, []int{http.StatusOK, http.StatusUnauthorized}, read.StatusCode)

	checkSession(t, first, cookie, http.StatusUnauthorized)
	checkSession(t, second, cookie, http.StatusUnauthorized)
}

func TestRedisSessionFollowsLoadedAccounts(t *testing.T) {
	cfg := test.NewSessionConfig(t, "redis")
	original := test.NewSessionWorld(t, cfg)
	cookie := original.Login()
	changed := user.Users{{Name: "alice", PasswordHash: test.PasswordHash(t, "changed")}}

	for _, tt := range []struct {
		name   string
		users  user.Users
		status int
	}{
		{"unchanged", cfg.Users, http.StatusOK},
		{"password changed", changed, http.StatusUnauthorized},
		{"account removed", user.Users{}, http.StatusUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			updated := *cfg
			updated.Users = tt.users
			checkSession(t, test.NewSessionWorld(t, &updated), cookie, tt.status)
			checkSession(t, original, cookie, http.StatusOK)
		})
	}
}

func TestSessionRejectsUnsafeRequestsWithoutCurrentProof(t *testing.T) {
	world := test.NewSessionWorld(t, test.NewSessionConfig(t, "ttlcache"))
	preSession := world.SessionProof()
	beforeLogin := world.SessionProof()
	signedIn := world.LoginWithProof(beforeLogin)

	for _, tt := range []struct {
		name, method, path string
		session            http.Header
		proof              string
	}{
		{"login without proof", http.MethodPost, "login", preSession, ""},
		{"login with wrong proof", http.MethodPost, "login", preSession, "invalid"},
		{"write without proof", http.MethodPut, "me", signedIn, ""},
		{"write with wrong proof", http.MethodPut, "me", signedIn, "invalid"},
		{"write with old proof", http.MethodPut, "me", signedIn, beforeLogin.Get("X-Csrf-Token")},
		{"logout without proof", http.MethodPost, "logout", signedIn, ""},
		{"logout with wrong proof", http.MethodPost, "logout", signedIn, "invalid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{"Cookie": {tt.session.Get("Cookie")}}
			if tt.proof != "" {
				header.Set("X-Csrf-Token", tt.proof)
			}
			res, err := world.ResponseWithNoBody(t.Context(), world.PathServerURL("https", tt.path), tt.method, header)
			require.NoError(t, err)
			require.Equal(t, http.StatusForbidden, res.StatusCode)
			require.Empty(t, res.Cookies())
		})
	}

	checkSession(t, world, signedIn, http.StatusOK)
	checkSession(t, world, world.LoginWithProof(preSession), http.StatusOK)
}

func TestSessionStoreOutage(t *testing.T) {
	cfg := test.NewSessionConfig(t, "redis")
	healthy := test.NewSessionWorld(t, cfg)
	preSession := healthy.SessionProof()
	signedIn := healthy.Login()

	unavailable := *cfg
	unavailable.Store = &driver.Config{Kind: "redis", Options: map[string]any{
		"url": "redis://127.0.0.1:1?max_retries=-1&dial_timeout=50ms",
	}}
	world := test.NewSessionWorld(t, &unavailable, test.WithWorldOpaqueTokens(t, nil))
	world.HandleHello()
	world.HandleRoute("GET /reports", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusNoContent)
	}), http.WithRouteAuth(auth.Opaque, "reports:list"))
	bearer := http.Header{http.AuthorizationKey: {"Bearer " + test.OpaqueToken("reports")}}

	for _, tt := range []struct {
		method, path string
		header       http.Header
		status       int
	}{
		{http.MethodGet, "csrf", nil, http.StatusServiceUnavailable},
		{http.MethodPost, "login", preSession, http.StatusServiceUnavailable},
		{http.MethodPost, "logout", signedIn, http.StatusServiceUnavailable},
		{http.MethodGet, "me", signedIn, http.StatusServiceUnavailable},
		{http.MethodGet, "hello", signedIn, http.StatusOK},
		{http.MethodGet, "reports", bearer, http.StatusNoContent},
	} {
		t.Run(tt.path, func(t *testing.T) {
			res, err := world.ResponseWithNoBody(t.Context(), world.PathServerURL("https", tt.path), tt.method, tt.header)
			require.NoError(t, err)
			require.Equal(t, tt.status, res.StatusCode)
			require.Empty(t, res.Cookies())
		})
	}
	checkSession(t, healthy, signedIn, http.StatusOK)
}

func TestMVCLoginRequiresConfiguredSessions(t *testing.T) {
	for _, tt := range []struct {
		name string
		opts []test.WorldOption
	}{
		{"disabled HTTP", nil},
		{"disabled accounts", []test.WorldOption{test.WithWorldHTTP()}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			world := test.NewWorld(t, tt.opts...)
			registerLogin(world)
			requireNoLogin(t, world.Start())
		})
	}
}

func TestMVCProtectedRoutesWithoutSessionStore(t *testing.T) {
	world := test.NewWorld(t, test.WithWorldSession(&session.Config{Users: user.Users{}}))
	registerLogin(world)
	action := mvc.Action[any]{Handle: func(context.Context) (*mvc.View, *any, error) {
		t.Error("protected action ran without a session store")
		return nil, nil, nil
	}}
	// Even a registered public destination cannot enable a disabled session store.
	world.MVCServer.Get("/sign-in", action)
	private := []mvc.RouteOption{mvc.WithRouteAuth(auth.Session, "logs:view"), mvc.WithSessionRedirect("/sign-in")}
	world.MVCServer.Get("/logs", action, private...)
	world.MVCServer.Put("/logs", action, private...)
	requireNoLogin(t, world.Start())

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		header := http.Header{http.AcceptKey: {media.HTML}}
		if method == http.MethodPut {
			header.Set(http.HXRequestKey, "true")
		}
		res, err := world.ResponseWithNoBody(t.Context(), world.PathServerURL("https", "logs"), method, header)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, res.StatusCode, method)
		require.Empty(t, res.Header.Get(http.LocationKey))
		require.Empty(t, res.Header.Get(http.HXRedirectKey))
		require.Equal(t, "no-store", res.Header.Get(http.CacheControlKey))
	}
}

func requireNoLogin(t *testing.T, world *test.World) {
	t.Helper()
	require.Nil(t, world.Sessions)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req := httptest.NewRequestWithContext(t.Context(), method, "/login", http.NoBody)
		_, pattern := world.Mux.Handler(req)
		require.Empty(t, pattern, method)
	}
}

func TestMVCSessionRedirectPerRoute(t *testing.T) {
	world := newLoginWorld(t, test.NewSessionConfig(t, "ttlcache"))
	for _, tt := range []struct {
		path, location, cacheControl string
		code                         int
	}{
		{"events", "/staff/sign-in", "private, no-store", http.StatusSeeOther},
		{"reports", "/staff/sign-in", "no-store", http.StatusSeeOther},
		{"account", "", "no-store", http.StatusUnauthorized},
		{"invalid", "", "no-store", http.StatusUnauthorized},
	} {
		t.Run(tt.path, func(t *testing.T) {
			url := world.PathServerURL("https", tt.path)
			res, err := world.GetNoBody(t.Context(), url, nil)
			require.NoError(t, err)
			require.Equal(t, tt.code, res.StatusCode)
			require.Equal(t, tt.location, res.Header.Get(http.LocationKey))
			require.Equal(t, tt.cacheControl, res.Header.Get(http.CacheControlKey))
			require.Empty(t, res.Header.Get(http.HXRedirectKey))

			if tt.location != "" {
				res, body, err := world.GetBody(t.Context(), url, http.Header{http.HXRequestKey: {"true"}})
				require.NoError(t, err)
				require.Equal(t, http.StatusNoContent, res.StatusCode)
				require.Equal(t, tt.location, res.Header.Get(http.HXRedirectKey))
				require.Equal(t, tt.cacheControl, res.Header.Get(http.CacheControlKey))
				require.Empty(t, res.Header.Get(http.LocationKey))
				require.Empty(t, body)
			}
		})
	}
}

func TestMVCLoginProtectsPagesAndFragments(t *testing.T) {
	world := newLoginWorld(t, test.NewSessionConfig(t, "ttlcache"),
		test.WithWorldAccessPolicy(t, "session-logs-read.csv"))
	ctx := t.Context()
	logs := world.PathServerURL("https", "logs")
	res, body, err := world.GetBody(ctx, logs, nil)
	require.NoError(t, err)
	requireSeeOther(t, res, body, "/login")

	res, body, err = world.GetBody(ctx, world.PathServerURL("https", "robots.txt"), nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.NotEmpty(t, body)

	signedIn := loginMVC(t, world)
	res, body, err = world.GetBody(ctx, logs, signedIn)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode, "granted page")
	require.Contains(t, body, test.Model.Title)
	require.Equal(t, "no-store", res.Header.Get(http.CacheControlKey))

	fragments := htmxHeaders(signedIn)
	requireMVCForbidden(t, world, fragments, http.MethodPut, "logs")
	requireMVCForbidden(t, world, fragments, http.MethodGet, "logs/activity")
	requireMVCForbidden(t, world, signedIn, http.MethodPost, "logout")
}

func requireSeeOther(t *testing.T, res *http.Response, body, location string) {
	t.Helper()
	require.Equal(t, http.StatusSeeOther, res.StatusCode)
	require.Equal(t, []string{location}, res.Header.Values(http.LocationKey))
	require.Empty(t, res.Header.Get(http.HXRedirectKey))
	require.Empty(t, body)
	require.Equal(t, "no-store", res.Header.Get(http.CacheControlKey))
}

func htmxHeaders(header http.Header) http.Header {
	h := header.Clone()
	h.Set(http.HXRequestKey, "true")
	return h
}

func requireMVCForbidden(t *testing.T, world *test.World, header http.Header, method, path string) {
	t.Helper()
	res, body, err := world.ResponseWithBody(t.Context(), world.PathServerURL("https", path), method, header, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusForbidden, res.StatusCode, "%s %s", method, path)
	require.Contains(t, body, "Forbidden")
	require.NotContains(t, body, test.Model.Title)
	require.Empty(t, res.Header.Get(http.LocationKey))
	require.Empty(t, res.Header.Get(http.HXRedirectKey))
	require.Equal(t, "no-store", res.Header.Get(http.CacheControlKey))
}

func TestMVCSessionProofCacheControl(t *testing.T) {
	world := newLoginWorld(t, test.NewSessionConfig(t, "ttlcache"),
		test.WithWorldAccessPolicy(t, "session-account-events.csv"))
	signedIn := loginMVC(t, world)
	proof := signedIn.Get("X-Csrf-Token")
	signedIn.Set("X-Csrf-Token", "untrusted")
	res, body, err := world.GetBody(t.Context(), world.PathServerURL("https", "events"), signedIn)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "private, no-store", res.Header.Get(http.CacheControlKey))
	require.Contains(t, body, `name="csrf-token" content="`+proof+`"`)

	for _, header := range []http.Header{signedIn, htmxHeaders(signedIn)} {
		res, body, err := world.GetBody(t.Context(), world.PathServerURL("https", "account"), header)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, res.StatusCode)
		require.Equal(t, "private, no-cache", res.Header.Get(http.CacheControlKey))
		require.NotContains(t, body, `name="csrf-token"`)
		require.NotContains(t, body, proof)
	}
}

func TestMVCHTMXRefreshAfterSessionExpiry(t *testing.T) {
	cfg := test.NewSessionConfig(t, "ttlcache")
	cfg.IdleTimeout = 3 * time.Second
	world := newLoginWorld(t, cfg, test.WithWorldAccessPolicy(t, "session-logs.csv"))
	ctx := t.Context()
	logs := world.PathServerURL("https", "logs")
	signedIn := loginMVC(t, world)
	signedIn.Del("X-Csrf-Token")
	res, body, err := world.GetBody(ctx, logs, signedIn)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)

	fragments := htmxHeaders(signedIn)
	requireMVCForbidden(t, world, fragments, http.MethodPut, "logs")
	fragments.Set("X-Csrf-Token", csrfProof(t, body, `name="csrf-token" content="`))
	for _, fragment := range []struct{ method, path string }{
		{http.MethodGet, "logs/activity"},
		{http.MethodPut, "logs"},
	} {
		url := world.PathServerURL("https", fragment.path)
		res, body, err := world.ResponseWithBody(ctx, url, fragment.method, fragments, http.NoBody)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, res.StatusCode, fragment.path)
		require.Contains(t, body, test.Model.Title)
		require.NotContains(t, body, "<html>")
	}

	time.Sleep(cfg.IdleTimeout)
	res, body, err = world.ResponseWithBody(ctx, logs, http.MethodPut, fragments, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, res.StatusCode)
	require.Equal(t, "/login", res.Header.Get(http.HXRedirectKey))
	require.Empty(t, res.Header.Get(http.LocationKey))
	require.Empty(t, body)
	require.Equal(t, "no-store", res.Header.Get(http.CacheControlKey))
}

func TestMVCLogoutWithoutViewerGrants(t *testing.T) {
	world := newLoginWorld(t, test.NewSessionConfig(t, "ttlcache"),
		test.WithWorldAccessPolicy(t, "session-logout.csv"))
	ctx := t.Context()
	signedIn := loginMVC(t, world)
	requireMVCForbidden(t, world, signedIn, http.MethodGet, "logs")
	fragments := htmxHeaders(signedIn)
	requireMVCForbidden(t, world, fragments, http.MethodPut, "logs")
	requireMVCForbidden(t, world, fragments, http.MethodGet, "logs/activity")

	logout := world.PathServerURL("https", "logout")
	missing := signedIn.Clone()
	missing.Del("X-Csrf-Token")
	res, err := world.ResponseWithNoBody(ctx, logout, http.MethodPost, missing)
	require.NoError(t, err)
	require.Equal(t, http.StatusForbidden, res.StatusCode, "logout without proof")
	require.Empty(t, res.Cookies())

	res, body, err := world.PostBody(ctx, logout, signedIn, http.NoBody)
	require.NoError(t, err)
	requireSeeOther(t, res, body, "/login")
	require.Len(t, res.Cookies(), 1)
	require.Negative(t, res.Cookies()[0].MaxAge)

	res, body, err = world.GetBody(ctx, world.PathServerURL("https", "logs"), signedIn)
	require.NoError(t, err)
	requireSeeOther(t, res, body, "/login")
}

func TestMVCLoginFailures(t *testing.T) {
	world := newLoginWorld(t, test.NewSessionConfig(t, "ttlcache"))
	header := loginForm(t, world, "")
	login := world.PathServerURL("https", "login")
	// Only the form body may supply credentials, even with a valid proof.
	res, err := world.ResponseWithNoBody(t.Context(), login+"?name=alice&password=password", http.MethodPost, header)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode, "query-only credentials")
	require.Empty(t, res.Cookies())

	for _, tt := range []struct {
		name, form, message string
		code                int
	}{
		{"malformed form", "name=alice&password=password&bad=%", "Bad Request", http.StatusBadRequest},
		{"missing proof", "name=alice&password=password", "Forbidden", http.StatusForbidden},
		{"unknown account", "name=unknown&password=password", "Invalid name or password", http.StatusUnauthorized},
		{"wrong password", "name=alice&password=wrong", "Invalid name or password", http.StatusUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := header.Clone()
			if tt.code == http.StatusForbidden {
				h.Del("X-Csrf-Token")
			}
			res, body, err := world.PostBody(t.Context(), login, h, strings.NewReader(tt.form))
			require.NoError(t, err)
			require.Equal(t, tt.code, res.StatusCode)
			require.Contains(t, body, tt.message)
			require.Empty(t, res.Cookies())
			require.Empty(t, res.Header.Get(http.LocationKey))
			require.Equal(t, "no-store", res.Header.Get(http.CacheControlKey))
			if tt.code == http.StatusUnauthorized {
				require.Contains(t, body, header.Get("X-Csrf-Token"))
			}
		})
	}

	t.Run("quota exhausted", func(t *testing.T) {
		const attempts uint64 = 5
		quota := test.NewLimiterConfig("user-id", "1s", 100)
		quota.Paths = map[string]limiter.PathConfig{
			"POST /login": {Kind: "ip", Tokens: new(attempts), Interval: new(time.Minute)},
		}
		world := newLoginWorld(t, test.NewSessionConfig(t, "ttlcache"), test.WithWorldServerLimiter(quota))
		header := loginForm(t, world, "")
		login := world.PathServerURL("https", "login")
		for range attempts {
			res, err := world.ResponseWithNoBody(t.Context(), login, http.MethodPost, header)
			require.NoError(t, err)
			require.Equal(t, http.StatusUnauthorized, res.StatusCode)
		}

		res, body, err := world.PostBody(t.Context(), login, header, strings.NewReader("name=alice&password=password"))
		require.NoError(t, err)
		require.Equal(t, http.StatusTooManyRequests, res.StatusCode)
		require.Contains(t, body, "Too Many Requests")
		require.Empty(t, res.Cookies())
		require.Empty(t, res.Header.Get(http.LocationKey))
		require.Equal(t, http.CacheControlNoStore, res.Header.Get(http.CacheControlKey))
	})
}

func TestMVCLoginRejectsEmptyAccounts(t *testing.T) {
	cfg := test.NewSessionConfig(t, "ttlcache")
	cfg.Users = user.Users{}
	empty := newLoginWorld(t, cfg)
	res, body, err := empty.PostBody(t.Context(), empty.PathServerURL("https", "login"), loginForm(t, empty, ""),
		strings.NewReader("name=alice&password=password"))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode, "empty account list")
	require.Contains(t, body, "Invalid name or password")
	require.Empty(t, res.Cookies())
}

func TestMVCLoginLeavesBearerAndWebhookRoutesIndependent(t *testing.T) {
	world := newLoginWorld(t, test.NewSessionConfig(t, "ttlcache"), test.WithWorldOpaqueTokens(t, nil))
	ctx := t.Context()
	world.RegisterEvents(ctx)
	world.HandleHello(http.WithRouteAuth(auth.Opaque, "hello:read"))

	res, err := world.GetNoBody(ctx, world.PathServerURL("https", "hello"), http.Header{http.HXRequestKey: {"true"}})
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode)
	require.Equal(t, "Bearer", res.Header.Get(http.WWWAuthenticateKey))
	require.Empty(t, res.Header.Get(http.LocationKey))
	require.Empty(t, res.Header.Get(http.HXRedirectKey))

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))
	target := events.ContextWithTarget(ctx, world.PathServerURL("https", "events"))
	unsigned := transportevents.NewSender(world.HTTPClient, nil)
	require.ErrorIs(t, unsigned.Send(target, e), events.NewHTTPResult(http.StatusBadRequest, ""))
	require.Nil(t, world.Event)
	test.RequireACK(t, world.Sender.Send(target, e))
	require.NotNil(t, world.Event)
}

func newLoginWorld(t *testing.T, cfg *session.Config, opts ...test.WorldOption) *test.World {
	t.Helper()
	defaults := []test.WorldOption{test.WithWorldSession(cfg), test.WithWorldCacheConfig(nil)}
	world := test.NewWorld(t, slices.Concat(defaults, opts)...)
	require.Nil(t, world.Cache)
	world.HTTPClient.CheckRedirect = http.IgnoreRedirect

	server := world.MVCServer
	registerLogin(world)
	server.StaticFile("/robots.txt", "static/robots.txt", mvc.WithStaticAuth(auth.None))
	errorView := server.NewFullView("views/error.tmpl")
	for _, code := range []int{http.StatusBadRequest, http.StatusForbidden, http.StatusTooManyRequests} {
		server.Error(code, func(context.Context) (*mvc.View, *mvc.Error[any]) {
			return errorView, &mvc.Error[any]{Message: http.StatusText(code)}
		})
	}
	full, partial := server.NewViewPair("views/hello.tmpl")
	action := mvc.Action[test.Page]{Handle: func(ctx context.Context) (*mvc.View, *test.Page, error) {
		if http.IsHTMX(meta.Request(ctx)) {
			return partial, &test.Model, nil
		}
		return full, &test.Model, nil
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

// The test site chooses its own form, fields, error message and destinations.
func registerLogin(world *test.World) {
	server, sessions := world.MVCServer, world.Sessions
	if sessions == nil {
		return
	}

	view := server.NewFullView("views/login.tmpl")
	type form struct {
		CSRF string
	}
	public := mvc.WithRouteAuth(auth.None)
	noStore := mvc.WithRouteCacheControl("no-store")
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

func csrfProof(t *testing.T, body, prefix string) string {
	t.Helper()
	proof, _, ok := strings.Cut(strings.CutAfter(body, prefix), `"`)
	require.True(t, ok)
	require.NotEmpty(t, proof)
	return proof
}

func loginForm(t *testing.T, world *test.World, cookie string) http.Header {
	t.Helper()
	h := http.Header{http.AcceptKey: {media.HTML}, http.ContentTypeKey: {"application/x-www-form-urlencoded"}}
	if cookie != "" {
		h.Set("Cookie", cookie)
	}
	res, body, err := world.GetBody(t.Context(), world.PathServerURL("https", "login"), h)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "no-store", res.Header.Get(http.CacheControlKey))
	require.Contains(t, body, `<form method="post" action="/login"`)
	require.NotContains(t, body, `name="csrf-token"`, "public login uses its own form model")
	h.Set("X-Csrf-Token", csrfProof(t, body, `data-csrf="`))
	if cookie == "" {
		h.Set("Cookie", test.SessionCookie(t, res))
	}
	return h
}

func loginMVC(t *testing.T, world *test.World) http.Header {
	t.Helper()
	pre := loginForm(t, world, "")
	login := world.PathServerURL("https", "login") + "?return=https://example.org"
	res, body, err := world.PostBody(t.Context(), login, pre, strings.NewReader("name=alice&password=password&return=//example.org"))
	require.NoError(t, err)
	requireSeeOther(t, res, body, "/logs")
	signedIn := loginForm(t, world, test.SessionCookie(t, res))
	require.NotEqual(t, pre.Get("Cookie"), signedIn.Get("Cookie"))
	require.NotEqual(t, pre.Get("X-Csrf-Token"), signedIn.Get("X-Csrf-Token"))
	return signedIn
}

func checkSession(t *testing.T, world *test.World, header http.Header, code int) {
	t.Helper()
	res, body, err := world.GetBody(t.Context(), world.PathServerURL("https", "me"), header)
	require.NoError(t, err)
	require.Equal(t, code, res.StatusCode)
	if code == http.StatusOK {
		require.Equal(t, "user:alice", body)
	}
}
