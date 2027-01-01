package http_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/events"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	transportevents "github.com/alexfalkowski/go-service/v4/transport/http/events"
	"github.com/alexfalkowski/go-service/v4/transport/limiter"
	"github.com/stretchr/testify/require"
)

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
			world.RegisterLogin()
			requireNoLogin(t, world.Start())
		})
	}
}

func TestMVCProtectedRoutesWithoutSessionStore(t *testing.T) {
	cfg := test.NewSessionConfig(t, "ttlcache")
	cfg.Store = nil
	world := test.NewWorld(t, test.WithWorldSession(cfg))
	world.RegisterLogin()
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
		res, _ := test.SessionRequest(t, world, method, "logs", header)
		require.Equal(t, http.StatusUnauthorized, res.StatusCode, method)
		require.Empty(t, res.Header.Get(http.LocationKey))
		require.Empty(t, res.Header.Get(http.HXRedirectKey))
		require.Equal(t, http.CacheControlNoStore, res.Header.Get(http.CacheControlKey))
	}
}

func TestMVCSessionRedirectPerRoute(t *testing.T) {
	world := test.NewLoginWorld(t)
	for _, tt := range []struct {
		path, location, cacheControl string
		code                         int
	}{
		{"events", "/staff/sign-in", "private, no-store", http.StatusSeeOther},
		{"reports", "/staff/sign-in", http.CacheControlNoStore, http.StatusSeeOther},
		{"account", "", http.CacheControlNoStore, http.StatusUnauthorized},
		{"invalid", "", http.CacheControlNoStore, http.StatusUnauthorized},
	} {
		t.Run(tt.path, func(t *testing.T) {
			res, _ := test.SessionRequest(t, world, http.MethodGet, tt.path, nil)
			require.Equal(t, tt.code, res.StatusCode)
			require.Equal(t, tt.location, res.Header.Get(http.LocationKey))
			require.Equal(t, tt.cacheControl, res.Header.Get(http.CacheControlKey))
			require.Empty(t, res.Header.Get(http.HXRedirectKey))

			if !strings.IsEmpty(tt.location) {
				res, body := test.SessionRequest(t, world, http.MethodGet, tt.path, http.Header{http.HXRequestKey: {"true"}})
				requireHTMXRedirect(t, res, body, tt.location, tt.cacheControl)
			}
		})
	}
}

func TestMVCLoginProtectsPagesAndFragments(t *testing.T) {
	world := test.NewLoginWorld(t, test.WithWorldAccessPolicy(t, "session-logs-read.csv"))
	res, body := test.SessionRequest(t, world, http.MethodGet, "logs", nil)
	test.RequireSeeOther(t, res, body, "/login")

	res, body = test.SessionRequest(t, world, http.MethodGet, "robots.txt", nil)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.NotEmpty(t, body)

	signedIn := world.LoginMVC()
	res, body = test.SessionRequest(t, world, http.MethodGet, "logs", signedIn)
	require.Equal(t, http.StatusOK, res.StatusCode, "granted page")
	require.Contains(t, body, test.Model.Title)
	require.Equal(t, http.CacheControlNoStore, res.Header.Get(http.CacheControlKey))

	fragments := htmxHeaders(signedIn)
	requireMVCForbidden(t, world, fragments, http.MethodPut, "logs")
	requireMVCForbidden(t, world, fragments, http.MethodGet, "logs/activity")
	requireMVCForbidden(t, world, signedIn, http.MethodPost, "logout")
}

func TestMVCSessionProofCacheControl(t *testing.T) {
	world := test.NewLoginWorld(t, test.WithWorldAccessPolicy(t, "session-account-events.csv"))
	signedIn := world.LoginMVC()
	proof := signedIn.Get("X-Csrf-Token")
	signedIn.Set("X-Csrf-Token", "untrusted")
	res, body := test.SessionRequest(t, world, http.MethodGet, "events", signedIn)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "private, no-store", res.Header.Get(http.CacheControlKey))
	require.Contains(t, body, `name="csrf-token" content="`+proof+`"`)

	for _, header := range []http.Header{signedIn, htmxHeaders(signedIn)} {
		res, body := test.SessionRequest(t, world, http.MethodGet, "account", header)
		require.Equal(t, http.StatusOK, res.StatusCode)
		require.Equal(t, "private, no-cache", res.Header.Get(http.CacheControlKey))
		require.NotContains(t, body, `name="csrf-token"`)
		require.NotContains(t, body, proof)
	}
}

func TestMVCHTMXRefreshAfterSessionExpiry(t *testing.T) {
	cfg := test.NewSessionConfig(t, "ttlcache")
	cfg.IdleTimeout = 3 * time.Second
	world := test.NewLoginWorld(t, test.WithWorldSession(cfg), test.WithWorldAccessPolicy(t, "session-logs.csv"))
	signedIn := world.LoginMVC()
	signedIn.Del("X-Csrf-Token")
	res, body := test.SessionRequest(t, world, http.MethodGet, "logs", signedIn)
	require.Equal(t, http.StatusOK, res.StatusCode)

	fragments := htmxHeaders(signedIn)
	requireMVCForbidden(t, world, fragments, http.MethodPut, "logs")
	fragments.Set("X-Csrf-Token", test.CSRFProof(t, body, `name="csrf-token" content="`))
	for _, fragment := range []struct{ method, path string }{
		{http.MethodGet, "logs/activity"},
		{http.MethodPut, "logs"},
	} {
		res, body := test.SessionRequest(t, world, fragment.method, fragment.path, fragments)
		require.Equal(t, http.StatusOK, res.StatusCode, fragment.path)
		require.Contains(t, body, test.Model.Title)
		require.NotContains(t, body, "<html>")
	}

	time.Sleep(cfg.IdleTimeout)
	res, body = test.SessionRequest(t, world, http.MethodPut, "logs", fragments)
	requireHTMXRedirect(t, res, body, "/login", http.CacheControlNoStore)
}

func TestMVCLogoutWithoutViewerGrants(t *testing.T) {
	world := test.NewLoginWorld(t, test.WithWorldAccessPolicy(t, "session-logout.csv"))
	signedIn := world.LoginMVC()
	requireMVCForbidden(t, world, signedIn, http.MethodGet, "logs")
	fragments := htmxHeaders(signedIn)
	requireMVCForbidden(t, world, fragments, http.MethodPut, "logs")
	requireMVCForbidden(t, world, fragments, http.MethodGet, "logs/activity")

	missing := signedIn.Clone()
	missing.Del("X-Csrf-Token")
	res, _ := test.SessionRequest(t, world, http.MethodPost, "logout", missing)
	require.Equal(t, http.StatusForbidden, res.StatusCode, "logout without proof")
	require.Empty(t, res.Cookies())

	res, body := test.SessionRequest(t, world, http.MethodPost, "logout", signedIn)
	test.RequireSeeOther(t, res, body, "/login")
	require.Len(t, res.Cookies(), 1)
	require.Negative(t, res.Cookies()[0].MaxAge)

	res, body = test.SessionRequest(t, world, http.MethodGet, "logs", signedIn)
	test.RequireSeeOther(t, res, body, "/login")
}

func TestMVCLoginFailures(t *testing.T) {
	world := test.NewLoginWorld(t)
	header := world.LoginForm("")
	login := world.PathServerURL("https", "login")
	// Only the form body may supply credentials, even with a valid proof.
	res, err := world.ResponseWithNoBody(t.Context(), login+"?name=alice&password=password", http.MethodPost, header)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode, "query-only credentials")
	require.Empty(t, res.Cookies())

	missing := header.Clone()
	missing.Del("X-Csrf-Token")
	for _, tt := range []struct {
		name          string
		header        http.Header
		form, message string
		code          int
	}{
		{"malformed form", header, "name=alice&password=password&bad=%", "Bad Request", http.StatusBadRequest},
		{"missing proof", missing, "name=alice&password=password", "Forbidden", http.StatusForbidden},
		{"unknown account", header, "name=unknown&password=password", "Invalid name or password", http.StatusUnauthorized},
		{"wrong password", header, "name=alice&password=wrong", "Invalid name or password", http.StatusUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, body := test.PostLogin(t, world, tt.header, tt.form)
			requireLoginFailure(t, res, body, tt.code, tt.message)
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
		world := test.NewLoginWorld(t, test.WithWorldServerLimiter(quota))
		header := world.LoginForm("")
		for range attempts {
			res, _ := test.SessionRequest(t, world, http.MethodPost, "login", header)
			require.Equal(t, http.StatusUnauthorized, res.StatusCode)
		}

		res, body := test.PostLogin(t, world, header, "name=alice&password=password")
		requireLoginFailure(t, res, body, http.StatusTooManyRequests, "Too Many Requests")
	})
}

func TestMVCLoginRejectsEmptyAccounts(t *testing.T) {
	cfg := test.NewSessionConfig(t, "ttlcache")
	t.Setenv("EMPTY_USERS", "")
	cfg.Users.Source = "env:EMPTY_USERS"
	empty := test.NewLoginWorld(t, test.WithWorldSession(cfg))
	res, body := test.PostLogin(t, empty, empty.LoginForm(""), "name=alice&password=password")
	requireLoginFailure(t, res, body, http.StatusUnauthorized, "Invalid name or password")
}

func TestMVCLoginLeavesBearerAndWebhookRoutesIndependent(t *testing.T) {
	world := test.NewLoginWorld(t, test.WithWorldOpaqueTokens(t, nil))
	ctx := t.Context()
	world.RegisterEvents(ctx)
	world.HandleHello(http.WithRouteAuth(auth.Opaque, "hello:read"))

	res, _ := test.SessionRequest(t, world, http.MethodGet, "hello", http.Header{http.HXRequestKey: {"true"}})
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

func requireNoLogin(t *testing.T, world *test.World) {
	t.Helper()
	require.Nil(t, world.Sessions)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req := httptest.NewRequestWithContext(t.Context(), method, "/login", http.NoBody)
		_, pattern := world.Mux.Handler(req)
		require.Empty(t, pattern, method)
	}
}

func htmxHeaders(header http.Header) http.Header {
	h := header.Clone()
	h.Set(http.HXRequestKey, "true")
	return h
}

func requireMVCForbidden(t *testing.T, world *test.World, header http.Header, method, path string) {
	t.Helper()
	res, body := test.SessionRequest(t, world, method, path, header)
	require.Equal(t, http.StatusForbidden, res.StatusCode, "%s %s", method, path)
	require.Contains(t, body, "Forbidden")
	require.NotContains(t, body, test.Model.Title)
	require.Empty(t, res.Header.Get(http.LocationKey))
	require.Empty(t, res.Header.Get(http.HXRedirectKey))
	require.Equal(t, http.CacheControlNoStore, res.Header.Get(http.CacheControlKey))
}

func requireHTMXRedirect(t *testing.T, res *http.Response, body, location, cacheControl string) {
	t.Helper()
	require.Equal(t, http.StatusNoContent, res.StatusCode)
	require.Equal(t, location, res.Header.Get(http.HXRedirectKey))
	require.Empty(t, res.Header.Get(http.LocationKey))
	require.Empty(t, body)
	require.Equal(t, cacheControl, res.Header.Get(http.CacheControlKey))
}

func requireLoginFailure(t *testing.T, res *http.Response, body string, code int, message string) {
	t.Helper()
	require.Equal(t, code, res.StatusCode)
	require.Contains(t, body, message)
	require.Empty(t, res.Cookies())
	require.Empty(t, res.Header.Get(http.LocationKey))
	require.Equal(t, http.CacheControlNoStore, res.Header.Get(http.CacheControlKey))
}
