package http_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	httptoken "github.com/alexfalkowski/go-service/v4/transport/http/token"
	"github.com/alexfalkowski/go-service/v4/transport/token"
	"github.com/alexfalkowski/go-service/v4/transport/token/errors"
	"github.com/stretchr/testify/require"
)

func TestUnaryHandlerAuthenticatesSupportedToken(t *testing.T) {
	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			cfg := test.NewToken()
			tkn := httptoken.NewToken(cfg, kind, test.FS, uuid.NewGenerator(), test.Name)

			world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP(),
				test.WithWorldToken(kind, tkn, tkn), test.WithWorldAccessPolicy(t, "http-post-hello.csv"))

			world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(kind, "hello:send"))

			header := http.Header{}
			header.Set(http.ContentTypeKey, media.JSON)
			header.Set(http.RequestIDKey, "test")
			header.Set(http.XForwardedForKey, "127.0.0.1")
			header.Set(http.GeolocationKey, "geo:47,11")

			url := world.PathServerURL("http", "hello")

			res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, res.StatusCode)
			require.Contains(t, body, "Hello test")
		})
	}
}

func TestAuthenticationPreservesRouteMisses(t *testing.T) {
	pages := []struct {
		path       string
		status     int
		message    string
		allow      string
		middleware string
	}{
		{"public", http.StatusOK, test.Model.Title, strings.Empty, "true"},
		{"missing", http.StatusNotFound, "Missing page", strings.Empty, strings.Empty},
		{"hello", http.StatusMethodNotAllowed, "Choose another method", http.MethodPost, strings.Empty},
	}

	for name, kind := range map[string]auth.Kind{"opaque": auth.Opaque, "jwt": auth.JWT, "paseto": auth.Paseto} {
		t.Run(name, func(t *testing.T) {
			world := newMixedAuthWorld(t, kind)

			for _, tt := range pages {
				t.Run("GET /"+tt.path, func(t *testing.T) {
					header := http.Header{http.AcceptKey: {media.HTML}}
					res, body, err := world.GetBody(t.Context(), world.PathServerURL("http", tt.path), header)
					require.NoError(t, err)
					require.Equal(t, tt.status, res.StatusCode)
					require.Equal(t, tt.allow, res.Header.Get("Allow"))
					require.Equal(t, tt.middleware, res.Header.Get("X-Test-Middleware"))
					require.NotEmpty(t, res.Header.Get(http.RateLimitKey))
					require.Equal(t, "text/html; charset=utf-8", res.Header.Get(http.ContentTypeKey))
					require.Contains(t, body, tt.message)
				})
			}

			t.Run("POST /hello", func(t *testing.T) {
				res, body, err := world.PostBody(t.Context(), world.PathServerURL("http", "hello"), nil, strings.NewReader(`{"name":"test"}`))
				require.NoError(t, err)
				require.Equal(t, http.StatusUnauthorized, res.StatusCode)
				require.Equal(t, "http: unauthorized", body)
			})
		})
	}
}

func TestOpaqueClientUsesProvisionedBearer(t *testing.T) {
	t.Setenv("REPORTS_TOKEN", test.OpaqueToken("reports"))
	cfg := test.NewOpaqueClientToken("env:REPORTS_TOKEN")
	tkn := httptoken.NewToken(cfg, auth.Opaque, test.FS, nil, "client")
	world := test.NewWorld(t, test.WithWorldHTTP(), test.WithWorldOpaqueTokens(t, tkn))
	world.HandleRoute("GET /reports", http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		_, _ = res.Write([]byte(meta.UserID(req.Context()).Value()))
	}), http.WithRouteAuth(auth.Opaque, "reports:list"))
	world.Start()

	url := world.PathServerURL("http", "reports")
	res, body, err := world.GetBody(t.Context(), url, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "reporting", body)

	t.Setenv("REPORTS_TOKEN", test.OpaqueToken("other"))
	res, _, err = world.GetBody(t.Context(), url, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusForbidden, res.StatusCode)

	t.Setenv("REPORTS_TOKEN", "")
	res, _, err = world.GetBody(t.Context(), url, nil)
	require.ErrorIs(t, err, errors.ErrInvalidConfig)
	require.Nil(t, res)
}

func TestOpaqueTokenAuthentication(t *testing.T) {
	world := test.NewWorld(t, test.WithWorldHTTP(), test.WithWorldOpaqueTokens(t, nil))
	handler := http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		_, _ = res.Write([]byte(meta.UserID(req.Context()).Value()))
	})
	world.HandleRoute("GET /reports", handler, http.WithRouteAuth(auth.Opaque, "reports:list"))
	world.HandleRoute("GET /reports/{id}", handler, http.WithRouteAuth(auth.Opaque, "reports:read"))
	world.HandleRoute("GET /public", handler)
	world.HandleRoute("GET /ops", handler, http.WithRouteOperation())
	world.Start()

	for _, tt := range []struct {
		name   string
		path   string
		bearer string
		status int
		body   string
	}{
		{"valid", "reports", test.OpaqueToken("reports"), http.StatusOK, "reporting"},
		{"missing", "reports", strings.Empty, http.StatusUnauthorized, "http: unauthorized"},
		{"invalid", "reports", "test_reports_B" + strings.Repeat("A", 42), http.StatusUnauthorized, "http: unauthorized"},
		{"expired", "reports", test.OpaqueToken("expired"), http.StatusUnauthorized, "http: unauthorized"},
		{"denied", "reports", test.OpaqueToken("other"), http.StatusForbidden, "http: forbidden"},
		{"different permission", "reports/42", test.OpaqueToken("reports"), http.StatusForbidden, "http: forbidden"},
		{"protected wildcard", "reports/42", strings.Empty, http.StatusUnauthorized, "http: unauthorized"},
		{"unknown route with invalid token", "missing", test.OpaqueToken("invalid"), http.StatusNotFound, "http: not found"},
		{"unknown route", "missing", test.OpaqueToken("reports"), http.StatusNotFound, "http: not found"},
		{"ignored bearer on public route", "public", test.OpaqueToken("reports"), http.StatusOK, strings.Empty},
		{"unauthenticated route", "public", strings.Empty, http.StatusOK, strings.Empty},
		{"operation", "ops", strings.Empty, http.StatusOK, strings.Empty},
	} {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			if !strings.IsEmpty(tt.bearer) {
				header.Set(http.AuthorizationKey, "Bearer "+tt.bearer)
			}

			res, body, err := world.GetBody(t.Context(), world.PathServerURL("http", tt.path), header)
			require.NoError(t, err)
			require.Equal(t, tt.status, res.StatusCode)
			require.Equal(t, tt.body, body)

			challenges := res.Header.Values("WWW-Authenticate")
			if tt.status == http.StatusUnauthorized {
				require.Equal(t, []string{"Bearer"}, challenges)
			} else {
				require.Empty(t, challenges)
			}
		})
	}
}

func TestOpaqueTokenRoutes(t *testing.T) {
	world, jwt := newTokenRouteWorld(t)
	signed, err := jwt.Generate("GET /reports/42", "reporting")
	require.NoError(t, err)
	ordinary, err := jwt.Generate("GET /signed", "reporting")
	require.NoError(t, err)

	bearer := "Bearer " + test.OpaqueToken("reports")
	denied := http.Header{http.AuthorizationKey: {"Bearer " + test.OpaqueToken("other")}}
	for _, tt := range []struct {
		name   string
		path   string
		header http.Header
		status int
		body   string
	}{
		{"authorized", "reports/42", http.Header{http.AuthorizationKey: {bearer}}, http.StatusOK, `"reporting"`},
		{"missing", "reports/42", nil, http.StatusUnauthorized, "http: unauthorized"},
		{"cookie only", "reports/42", http.Header{"Cookie": {"session=test"}}, http.StatusUnauthorized, "http: unauthorized"},
		{"signed only", "reports/42", http.Header{http.AuthorizationKey: {"Bearer " + bytes.String(signed)}}, http.StatusUnauthorized, "http: unauthorized"},
		{"ambiguous", "reports/42", http.Header{http.AuthorizationKey: {bearer, "Bearer " + bytes.String(signed)}}, http.StatusUnauthorized, "http: unauthorized"},
		{"malformed", "reports/42", http.Header{http.AuthorizationKey: {"Basic test"}}, http.StatusBadRequest, "http: bad request"},
		{"expired", "reports/42", http.Header{http.AuthorizationKey: {"Bearer " + test.OpaqueToken("expired")}}, http.StatusUnauthorized, "http: unauthorized"},
		{"incorrect", "reports/42", http.Header{http.AuthorizationKey: {bearer + "x"}}, http.StatusUnauthorized, "http: unauthorized"},
		{"denied", "reports/42", denied, http.StatusForbidden, "http: forbidden"},
		{"operation overlap without token", "reports/ops", nil, http.StatusUnauthorized, "http: unauthorized"},
		{"operation overlap without grant", "reports/ops", denied, http.StatusForbidden, "http: forbidden"},
		{"both options without token", "private", nil, http.StatusUnauthorized, "http: unauthorized"},
		{"both options without grant", "private", http.Header{http.AuthorizationKey: {bearer}}, http.StatusForbidden, "http: forbidden"},
		{"ordinary JWT", "signed", http.Header{http.AuthorizationKey: {"Bearer " + bytes.String(ordinary)}}, http.StatusOK, `"reporting"`},
		{"opaque on JWT route", "signed", http.Header{http.AuthorizationKey: {bearer}}, http.StatusUnauthorized, "http: unauthorized"},
		{"authorized static file", "assets/robots.txt", http.Header{http.AuthorizationKey: {bearer}}, http.StatusOK, "User-agent: *\nAllow: /"},
		{"missing static token", "assets/robots.txt", nil, http.StatusUnauthorized, "http: unauthorized"},
		{"denied static file", "assets/robots.txt", denied, http.StatusForbidden, "http: forbidden"},
		{"denied MVC view", "dashboard", denied, http.StatusForbidden, "http: forbidden"},
		{"public", "events", http.Header{http.AuthorizationKey: {bearer}}, http.StatusOK, `""`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, body, err := world.GetBody(t.Context(), world.PathServerURL("https", tt.path), tt.header)
			require.NoError(t, err)
			require.Equal(t, tt.status, res.StatusCode)
			require.Equal(t, tt.body, body)
			require.Empty(t, res.Header.Get(http.LocationKey))
			if tt.status != http.StatusOK {
				require.Empty(t, res.Header.Get("X-Test-Middleware"))
			}
			switch tt.status {
			case http.StatusUnauthorized:
				require.Equal(t, []string{"Bearer"}, res.Header.Values(http.WWWAuthenticateKey))
				require.Empty(t, res.Header.Get(http.RateLimitKey))
			case http.StatusForbidden:
				require.Empty(t, res.Header.Values(http.WWWAuthenticateKey))
				require.NotEmpty(t, res.Header.Get(http.RateLimitKey))
			}
		})
	}

	header := http.Header{http.AuthorizationKey: {bearer}}
	url := world.PathServerURL("https", "greet.v1.GreeterService/SayHello")
	res, body, err := world.PostBody(t.Context(), url, header, strings.NewReader(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Contains(t, body, "Hello test")

	res, _, err = world.PostBody(t.Context(), url, denied, strings.NewReader(`{}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusForbidden, res.StatusCode, "RPC requires its own grant")
	require.Empty(t, res.Header.Get("X-Test-Middleware"))

	res, body, err = world.GetBody(t.Context(), world.PathServerURL("https", "dashboard"), header)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Contains(t, body, test.Model.Title)

	res, _, err = world.PostBody(t.Context(), world.PathServerURL("https", "events"), header, strings.NewReader(`{}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, res.StatusCode, "webhook still requires a signature")
	require.Nil(t, world.Event)
}

func TestRouteAuthRejectsMiddlewareRewrites(t *testing.T) {
	cfg := test.NewInsecureTransportConfig()
	cfg.HTTP.Token = test.NewToken()
	cfg.HTTP.Token.Opaque = test.NewOpaqueConfig(t).Transport.HTTP.Token.Opaque
	jwt := token.NewToken(cfg.HTTP.Token, auth.JWT, test.FS, uuid.NewGenerator(), test.Name)
	rewrite := test.RequestMiddleware(func(req *http.Request) {
		switch req.URL.Path {
		case "/reports/path":
			req.URL.Path = "/signed"
		case "/reports/method":
			req.Method = http.MethodPost
		case "/reports/host":
			req.Host = "private.example"
		case "/reports/url-host":
			req.URL.Host = "private.example"
		case "/reports/escaped":
			req.URL.RawPath = "/reports%2Fescaped"
		case "/reports/query":
			req.URL.RawQuery = "sort=id"
		case "/public":
			req.URL.Path = "/signed"
		case "/signed/42":
			req.URL.Path = "/signed/43"
		}
	})
	world := test.NewWorld(t, test.WithWorldHTTP(test.RequestMiddleware(clearPattern), rewrite), test.WithWorldTransportConfig(cfg),
		test.WithWorldAccessPolicy(t, "http-rewrites.csv"))
	handler := http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set("X-Dispatched", "true")
	})
	world.HandleRoute("GET /reports/{id}", handler, http.WithRouteAuth(auth.Opaque, "reports:read"))
	world.HandleRoute("CONNECT /reports/{id}", handler, http.WithRouteAuth(auth.Opaque, "reports:connect"))
	world.HandleRoute("POST /reports/{id}", handler, http.WithRouteAuth(auth.JWT, "reports:write"))
	world.HandleRoute("GET private.example/reports/{id}", handler, http.WithRouteAuth(auth.JWT, "reports:private"))
	world.HandleRoute("GET /{id}", handler, http.WithRouteAuth(auth.JWT, "resources:read"))
	world.HandleRoute("GET /public", handler)
	world.HandleRoute("GET /signed", handler, http.WithRouteAuth(auth.JWT, "signed:list"))
	world.HandleRoute("GET /signed/{id}", handler, http.WithRouteAuth(auth.JWT, "signed:read"))
	world.Start()

	signed, err := jwt.Generate("GET /signed/42", "reporting")
	require.NoError(t, err)
	opaque := http.Header{http.AuthorizationKey: {"Bearer " + test.OpaqueToken("reports")}}
	for _, tt := range []struct {
		method string
		path   string
		header http.Header
		status int
	}{
		{http.MethodGet, "reports/path", opaque, http.StatusForbidden},
		{http.MethodGet, "reports/method", opaque, http.StatusForbidden},
		{http.MethodGet, "reports/host", opaque, http.StatusForbidden},
		{http.MethodConnect, "reports/url-host", opaque, http.StatusForbidden},
		{http.MethodGet, "reports/url-host", opaque, http.StatusOK},
		{http.MethodConnect, "reports/query", opaque, http.StatusOK},
		{http.MethodGet, "reports/escaped", opaque, http.StatusForbidden},
		{http.MethodGet, "public", nil, http.StatusForbidden},
		{http.MethodGet, "signed/42", http.Header{http.AuthorizationKey: {"Bearer " + bytes.String(signed)}}, http.StatusForbidden},
		{http.MethodGet, "reports/query", opaque, http.StatusOK},
	} {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			res, err := world.ResponseWithNoBody(t.Context(), world.PathServerURL("http", tt.path), tt.method, tt.header)
			require.NoError(t, err)
			require.Equal(t, tt.status, res.StatusCode)
			require.Equal(t, tt.status == http.StatusOK, res.Header.Get("X-Dispatched") == "true", "rejected rewrites must not reach the handler")
		})
	}
}

func TestMiddlewareRewritesWithoutConfiguredVerifiers(t *testing.T) {
	rewrite := test.RequestMiddleware(func(req *http.Request) {
		req.URL.Path = "/hello"
	})
	for _, tt := range []struct {
		name             string
		kind             auth.Kind
		status           int
		destinationCache string
		permission       string
	}{
		{"no authentication", auth.None, http.StatusNoContent, "", ""},
		{"destination cache policy", auth.None, http.StatusNoContent, "private, no-cache", ""},
		{"explicit token route", auth.Opaque, http.StatusForbidden, "", "hello:read"},
		{"explicit session route", auth.Session, http.StatusForbidden, "", "hello:read"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			world := test.NewWorld(t, test.WithWorldHTTP(rewrite))
			world.RestServer.Get("/public", test.RestContent, http.WithRouteAuth(auth.None), http.WithRouteCacheControl("public, max-age=300"))
			world.HandleRoute("GET /hello", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
				res.WriteHeader(http.StatusNoContent)
			}), http.WithRouteAuth(tt.kind, tt.permission), http.WithRouteCacheControl(tt.destinationCache))
			world.Start()

			res, err := world.GetNoBody(t.Context(), world.PathServerURL("http", "public"), nil)
			require.NoError(t, err)
			require.Equal(t, tt.status, res.StatusCode)
			if tt.kind == auth.None {
				require.Equal(t, tt.destinationCache, res.Header.Get(http.CacheControlKey))
			}

			if tt.kind == auth.Session {
				res, err = world.GetNoBody(t.Context(), world.PathServerURL("http", "missing"), nil)
				require.NoError(t, err)
				require.Equal(t, http.StatusNotFound, res.StatusCode)
			}
		})
	}
}

func TestRouteTokenRequiresConfiguration(t *testing.T) {
	cfg := test.NewOpaqueConfig(t).Transport.HTTP.Token
	for _, tt := range []struct {
		name   string
		kind   auth.Kind
		config *token.Config
		status int
	}{
		{"no authentication configured", auth.Opaque, nil, http.StatusUnauthorized},
		{"unknown kind without verifier", 255, nil, http.StatusUnauthorized},
		{"unknown kind", 255, cfg, http.StatusUnauthorized},
		{"no opaque registry", auth.Opaque, test.NewToken(), http.StatusUnauthorized},
		{"no access policy", auth.Opaque, cfg, http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			transport := test.NewInsecureTransportConfig()
			transport.HTTP.Token = tt.config
			world := test.NewWorld(t, test.WithWorldHTTP(&test.HeaderHandler{}), test.WithWorldTransportConfig(transport))
			const cacheControl = "private, no-store"
			world.RestServer.Get("/reports", test.RestContent, http.WithRouteAuth(tt.kind, "reports:list"), http.WithRouteCacheControl(cacheControl))
			world.MVCServer.StaticFile("/robots.txt", "static/robots.txt", mvc.WithStaticAuth(tt.kind, "assets:read"), mvc.WithStaticCacheControl(cacheControl))
			world.Start()

			header := http.Header{http.AuthorizationKey: {"Bearer " + test.OpaqueToken("reports")}}
			for _, path := range []string{"reports", "robots.txt"} {
				res, _, err := world.GetBody(t.Context(), world.PathServerURL("http", path), header)
				require.NoError(t, err)
				require.Equal(t, tt.status, res.StatusCode, path)
				require.Equal(t, cacheControl, res.Header.Get(http.CacheControlKey), path)
				require.Empty(t, res.Header.Get("X-Test-Middleware"), path)
			}

			res, err := world.GetNoBody(t.Context(), world.PathServerURL("http", "missing"), nil)
			require.NoError(t, err)
			require.Equal(t, http.StatusNotFound, res.StatusCode)
			require.Empty(t, res.Header.Get("X-Test-Middleware"), "a miss must not reach application rewrites")
		})
	}
}

func TestSignedRouteTokenRequiresGrant(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind auth.Kind
	}{
		{"jwt", auth.JWT},
		{"paseto", auth.Paseto},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := test.NewInsecureTransportConfig()
			cfg.HTTP.Token = test.NewToken()
			cfg.HTTP.Token.Opaque = test.NewOpaqueConfig(t).Transport.HTTP.Token.Opaque
			issuer := token.NewToken(cfg.HTTP.Token, tc.kind, test.FS, uuid.NewGenerator(), test.Name)
			world := test.NewWorld(t, test.WithWorldHTTP(), test.WithWorldTransportConfig(cfg),
				test.WithWorldAccessPolicy(t, "http-report-by-id.csv"))
			world.RestServer.Get("/reports/{id}", test.RestContent, http.WithRouteAuth(tc.kind, "reports:read"))
			world.Start()

			url := world.PathServerURL("http", "reports/42")
			for _, tt := range []struct {
				subject  string
				audience string
				status   int
			}{
				{"reporting", "GET /reports/42", http.StatusOK},
				{"other", "GET /reports/42", http.StatusForbidden},
				{"reporting", "GET /reports/43", http.StatusUnauthorized},
			} {
				raw, err := issuer.Generate(tt.audience, tt.subject)
				require.NoError(t, err)
				header := http.Header{http.AuthorizationKey: {"Bearer " + bytes.String(raw)}}
				res, err := world.GetNoBody(t.Context(), url, header)
				require.NoError(t, err)
				require.Equal(t, tt.status, res.StatusCode, "%s %s", tt.subject, tt.audience)
			}
		})
	}
}

func TestProtectedRouteRequiresAccessPolicy(t *testing.T) {
	for name, kind := range map[string]auth.Kind{"jwt": auth.JWT, "paseto": auth.Paseto, "opaque": auth.Opaque} {
		t.Run(name, func(t *testing.T) {
			cfg := test.NewToken()
			cfg.Opaque = test.NewOpaqueConfig(t).Transport.HTTP.Token.Opaque
			tkn := token.NewToken(cfg, kind, test.FS, uuid.NewGenerator(), test.Name)
			bearer := test.OpaqueToken("reports")
			if kind != auth.Opaque {
				raw, err := tkn.Generate("GET /reports", "reporting")
				require.NoError(t, err)
				bearer = bytes.String(raw)
			}

			world := test.NewWorld(t, test.WithWorldHTTP(&test.HeaderHandler{}), test.WithWorldToken(kind, nil, tkn))
			world.RestServer.Get("/reports", test.RestContent, http.WithRouteAuth(kind, "reports:list"))
			world.Start()

			header := http.Header{http.AuthorizationKey: {"Bearer " + bearer}}
			res, body, err := world.GetBody(t.Context(), world.PathServerURL("http", "reports"), header)
			require.NoError(t, err)
			require.Equal(t, http.StatusForbidden, res.StatusCode)
			require.Equal(t, "http: forbidden", body)
			require.Empty(t, res.Header.Get("X-Test-Middleware"))
		})
	}
}

func TestUnaryHandlerRejectsUnknownTokenKind(t *testing.T) {
	cfg := test.NewToken()
	require.Nil(t, httptoken.NewToken(cfg, 255, test.FS, nil, test.Name))

	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator("test", nil), test.NewVerifier("test")),
		test.WithWorldHTTP(),
	)

	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(255, "hello:send"))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode)
	require.Equal(t, "http: unauthorized", body)
}

func TestUnaryHandlerAcceptsValidAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator("test", nil), test.NewVerifier("test")),
		test.WithWorldHTTP(),
		test.WithWorldAccessPolicy(t, "http-post-hello.csv"),
	)

	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(auth.JWT, "hello:send"))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")
	header.Set(http.XForwardedForKey, "127.0.0.1")

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.NotEmpty(t, body)
}

func TestUnaryHandlerRejectsDeniedAccess(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator("test", nil), test.NewVerifier("test")),
		test.WithWorldAccessPolicy(t, "http-post-other.csv"),
		test.WithWorldHTTP(),
	)

	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(auth.JWT, "hello:send"))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusForbidden, res.StatusCode)
	require.Equal(t, "http: forbidden", body)
}

func TestAuthDoesNotBypassApplicationMetricsPath(t *testing.T) {
	world := test.NewWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(auth.JWT, nil, test.NewVerifier("test")), test.WithWorldHTTP())

	world.HandleRoute("GET /admin/metrics", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		_, _ = res.Write([]byte("secret"))
	}), http.WithRouteAuth(auth.JWT, "metrics:read"))
	world.Start()

	res, body, err := world.ResponseWithBody(t.Context(), world.PathServerURL("http", "admin/metrics"), http.MethodGet, http.Header{}, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode)
	require.Equal(t, "http: unauthorized", body)
}

func TestRejectsInvalidAuthUnary(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	verifier := token.NewToken(test.NewToken(), auth.Paseto, test.FS, uuid.NewGenerator(), test.Name)
	generator := test.NewGenerator("secret-header.secret-claims.signature", nil)
	world := test.NewStartedWorld(t, test.WithWorldLogger(log), test.WithWorldToken(auth.Paseto, generator, verifier), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(auth.Paseto, "hello:send"))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode)
	require.Equal(t, "http: unauthorized", body)

	record := capture.RequireRecordWithMessage(t, "http: post /hello")
	require.Equal(t, "test", record.Attrs["request_id"].String())
	require.Equal(t, errors.ErrInvalidMatch.Error(), record.Attrs["error"].String())
	require.NotContains(t, record.Attrs, "authorization")
	require.NotContains(t, fmt.Sprint(record), "secret-")
}

func TestAuthUnaryWithAppend(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello)

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")
	header.Set(http.AuthorizationKey, "What Invalid")

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, res.StatusCode)
	require.NotEmpty(t, body)
}

func TestUnaryHandlerAcceptsLowercaseBearerScheme(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(auth.JWT, nil, test.NewVerifier("test")), test.WithWorldHTTP(),
		test.WithWorldAccessPolicy(t, "http-post-hello.csv"))

	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(auth.JWT, "hello:send"))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")
	header.Set(http.AuthorizationKey, "bearer test")

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.NotEmpty(t, body)
}

func TestUnaryHandlerRejectsMissingAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(auth.JWT, nil, test.NewVerifier("test")), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(auth.JWT, "hello:send"))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode)
	require.Equal(t, "http: unauthorized", body)
}

func TestUnaryHandlerRejectsEmptyAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator(strings.Empty, nil), test.NewVerifier("test")),
		test.WithWorldHTTP(),
	)

	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(auth.JWT, "hello:send"))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")

	url := world.PathServerURL("http", "hello")

	_, _, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "authorization is invalid")
}

func TestUnaryHandlerRejectsMissingClientAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(auth.JWT, nil, test.NewVerifier("test")), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(auth.JWT, "hello:send"))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode)
	require.Equal(t, "http: unauthorized", body)
}

func TestUnaryHandlerPropagatesTokenError(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator(strings.Empty, test.ErrGenerate), test.NewVerifier("test")),
		test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(auth.JWT, "hello:send"))

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")

	url := world.PathServerURL("http", "hello")

	_, _, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "token: generation issue")
}

func TestUnaryHandlerReturnsBreakerError(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(auth.JWT, test.NewGenerator(strings.Empty, test.ErrGenerate), test.NewVerifier("test")),
		test.WithWorldHTTP(),
	)

	var err error
	url := world.PathServerURL("http", "hello")

	for i := range 10 {
		t.Run("attempt-"+strconv.Itoa(i+1), func(t *testing.T) {
			header := http.Header{}
			header.Set(http.ContentTypeKey, media.JSON)
			header.Set(http.RequestIDKey, "test")

			_, _, err = world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
		})
	}
	require.Error(t, err)
}

func TestSessionRoutes(t *testing.T) {
	world := test.NewSessionWorld(t, test.NewSessionConfig(t, "ttlcache"),
		test.WithWorldHTTP(&test.HeaderHandler{}),
		test.WithWorldOpaqueTokens(t, nil),
		test.WithWorldAccessPolicy(t, "session-and-api.csv"))
	handler := http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		_, _ = res.Write([]byte(meta.UserID(req.Context()).Value()))
	})
	world.HandleRoute("POST /account/home", handler, http.WithRouteOperation())
	world.HandleRoute("GET /account/{page}", handler, http.WithRouteOperation(), http.WithRouteAuth(auth.Session, "account:view"))
	world.HandleRoute("GET /private", handler, http.WithRouteAuth(auth.Session, "private:view"), http.WithRouteOperation())
	world.HandleRoute("GET /api", handler, http.WithRouteAuth(auth.Session, "private:view"), http.WithRouteAuth(auth.Opaque, "api:read"))
	world.HandleRoute("GET /public", handler, http.WithRouteAuth(auth.Session), http.WithRouteAuth(auth.None))

	cookie := world.Login()
	bearer := "Bearer " + test.OpaqueToken("reports")
	bearerOnly := http.Header{http.AuthorizationKey: {bearer}}
	both := cookie.Clone()
	both.Set(http.AuthorizationKey, bearer)
	forgedSession := bearerOnly.Clone()
	forgedSession.Set("Cookie", "__Host-session=forged")
	invalidBearer := cookie.Clone()
	invalidBearer.Set(http.AuthorizationKey, "Bearer invalid")
	malformed := cookie.Clone()
	malformed.Set(http.AuthorizationKey, "Basic invalid")

	for _, tt := range []struct {
		name, path      string
		header          http.Header
		status          int
		body, challenge string
		cacheControl    string
	}{
		{"missing session", "account/home", nil, http.StatusUnauthorized, "", "", "no-store"},
		{"bearer does not authenticate session route", "account/home", bearerOnly, http.StatusUnauthorized, "", "", "no-store"},
		{"forged session with valid bearer", "account/home", forgedSession, http.StatusUnauthorized, "", "", "no-store"},
		{"session cookie only", "account/home", cookie, http.StatusOK, "user:alice", "", "no-store"},
		{"session identity wins on session route", "account/home", both, http.StatusOK, "user:alice", "", "no-store"},
		{"malformed authorization", "account/home", malformed, http.StatusBadRequest, "", "", ""},
		{"session without grant", "private", cookie, http.StatusForbidden, "", "", "no-store"},
		{"session does not authenticate bearer route", "api", cookie, http.StatusUnauthorized, "", "Bearer", ""},
		{"invalid bearer with valid session", "api", invalidBearer, http.StatusUnauthorized, "", "Bearer", ""},
		{"bearer identity wins on bearer route", "api", both, http.StatusOK, "reporting", "", ""},
		{"public ignores both credentials", "public", both, http.StatusOK, "", "", ""},
		{"missing route", "missing", nil, http.StatusNotFound, "", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, body, err := world.GetBody(t.Context(), world.PathServerURL("https", tt.path), tt.header)
			require.NoError(t, err)
			require.Equal(t, tt.status, res.StatusCode)
			require.Empty(t, res.Header.Get(http.LocationKey))
			require.Equal(t, tt.cacheControl, res.Header.Get(http.CacheControlKey))
			if tt.status == http.StatusOK {
				require.Equal(t, tt.body, body)
			}
			require.Equal(t, tt.challenge, res.Header.Get(http.WWWAuthenticateKey))
		})
	}

	res, err := world.ResponseWithNoBody(t.Context(), world.PathServerURL("https", "private"), http.MethodPost, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
	require.Equal(t, "GET, HEAD", res.Header.Get("Allow"))
	require.Empty(t, res.Header.Get("X-Test-Middleware"))
}

func TestSessionRouteRequiresConfigurationAndAccess(t *testing.T) {
	handler := http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusNoContent)
	})

	t.Run("sessions disabled", func(t *testing.T) {
		cfg := test.NewSessionConfig(t, "ttlcache")
		cfg.Store = nil
		world := test.NewSessionWorld(t, cfg, test.WithWorldOpaqueTokens(t, nil))
		require.Nil(t, world.Sessions)
		world.HandleRoute("GET /public", handler)
		world.HandleRoute("GET /account", handler, http.WithRouteAuth(auth.Session, "account:view"))

		bearer := http.Header{http.AuthorizationKey: {"Bearer " + test.OpaqueToken("reports")}}
		res, err := world.GetNoBody(t.Context(), world.PathServerURL("https", "public"), bearer)
		require.NoError(t, err)
		require.Equal(t, http.StatusNoContent, res.StatusCode)
		res, err = world.GetNoBody(t.Context(), world.PathServerURL("https", "account"), bearer)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, res.StatusCode)
		require.Empty(t, res.Header.Get(http.WWWAuthenticateKey))
	})

	t.Run("access disabled", func(t *testing.T) {
		world := test.NewSessionWorld(t, test.NewSessionConfig(t, "ttlcache"), test.WithWorldAccessController(nil))
		world.HandleRoute("GET /account", handler, http.WithRouteAuth(auth.Session, "account:view"))
		cookie := world.Login()
		res, err := world.GetNoBody(t.Context(), world.PathServerURL("https", "account"), cookie)
		require.NoError(t, err)
		require.Equal(t, http.StatusForbidden, res.StatusCode)
	})
}

func newTokenRouteWorld(t *testing.T) (*test.World, *httptoken.Token) {
	t.Helper()

	cfg := test.NewSecureTransportConfig()
	cfg.HTTP.Token = test.NewToken()
	cfg.HTTP.Token.Opaque = test.NewOpaqueConfig(t).Transport.HTTP.Token.Opaque
	jwt := httptoken.NewToken(cfg.HTTP.Token, auth.JWT, test.FS, uuid.NewGenerator(), test.Name)

	world := test.NewWorld(t, test.WithWorldHTTP(&test.HeaderHandler{}), test.WithWorldSecure(),
		test.WithWorldTransportConfig(cfg), test.WithWorldAccessPolicy(t, "http-reader.csv"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-id", "1s", 100)))
	identity := func(ctx context.Context) (*string, error) {
		user := meta.UserID(ctx).Value()
		return &user, nil
	}
	world.RestServer.Get("/reports/{id}", identity, http.WithRouteAuth(auth.Opaque, "reports:read"))
	world.RestServer.Get("/private", identity, http.WithRouteAuth(auth.Opaque, "private:view"), http.WithRouteOperation())
	world.RestServer.Get("/signed", identity, http.WithRouteAuth(auth.None), http.WithRouteAuth(auth.JWT, "signed:list"))
	world.RestServer.Get("/events", identity, http.WithRouteAuth(auth.Opaque), http.WithRouteAuth(auth.None))
	world.RestServer.Post("/reports/ops", test.NoContent, http.WithRouteOperation())
	world.RPCServer.Route("/greet.v1.GreeterService/SayHello", test.SuccessSayHello, http.WithRouteAuth(auth.Opaque, "greetings:send"))
	world.MVCServer.StaticPathValue("/assets/{file}", "file", "static", mvc.WithStaticAuth(auth.None), mvc.WithStaticAuth(auth.Opaque, "assets:read"))
	page := world.MVCServer.NewFullView("views/hello.tmpl")
	world.MVCServer.Get("/dashboard", mvc.Action[test.Page]{
		Handle: func(context.Context) (*mvc.View, *test.Page, error) {
			return page, &test.Model, nil
		},
	}, mvc.WithRouteAuth(auth.None), mvc.WithRouteAuth(auth.Opaque, "dashboard:view"))
	world.RegisterEvents(t.Context())
	return world.Start(), jwt
}

func newMixedAuthWorld(t *testing.T, kind auth.Kind) *test.World {
	t.Helper()

	var option test.WorldOption
	if kind == auth.Opaque {
		option = test.WithWorldOpaqueTokens(t, nil)
	} else {
		cfg := test.NewToken()
		option = test.WithWorldToken(kind, nil, token.NewToken(cfg, kind, test.FS, uuid.NewGenerator(), test.Name))
	}

	world := test.NewWorld(t, test.WithWorldHTTP(test.RequestMiddleware(clearPattern), &test.HeaderHandler{}), option,
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 100)),
	)
	world.RPCServer.Route("/hello", test.SuccessSayHello, http.WithRouteAuth(kind, "hello:send"))

	page := world.MVCServer.NewFullView("views/hello.tmpl")
	world.MVCServer.Get("/public", mvc.Action[test.Page]{
		Handle: func(context.Context) (*mvc.View, *test.Page, error) {
			return page, &test.Model, nil
		},
	}, mvc.WithRouteAuth(auth.None))

	view := world.MVCServer.NewFullView("views/error.tmpl")
	world.MVCServer.Error(http.StatusNotFound, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Missing page"}
	})
	world.MVCServer.Error(http.StatusMethodNotAllowed, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Choose another method"}
	})

	return world.Start()
}

func clearPattern(req *http.Request) {
	req.Pattern = strings.Empty
}
