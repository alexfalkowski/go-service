package http_test

import (
	"strconv"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/http/token"
	"github.com/alexfalkowski/go-service/v4/transport/limiter"
	"github.com/stretchr/testify/require"
)

func TestLimiterAllowsRequestsWithinConfiguredQuota(t *testing.T) {
	cfg := test.NewLimiterConfig("user-agent", "1s", 100)
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldClientLimiter(cfg),
		test.WithWorldServerLimiter(cfg),
		test.WithWorldHTTP(),
		test.WithWorldHello(),
	)

	url := world.PathServerURL("http", "hello")

	_, _, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
	require.NoError(t, err)

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "hello!", body)
}

func TestServerLimiter(t *testing.T) {
	keys := []struct {
		name string
		kind string
	}{
		{name: "limits by user agent", kind: "user-agent"},
		{name: "limits by IP address", kind: "ip"},
		{name: "limits by service method", kind: "service-method"},
		{name: "limits by transport service method", kind: "transport-service-method"},
	}

	for _, key := range keys {
		t.Run(key.name, func(t *testing.T) {
			world := test.NewStartedWorld(t,
				test.WithWorldTelemetry("otlp"),
				test.WithWorldServerLimiter(test.NewLimiterConfig(key.kind, "1s", 0)),
				test.WithWorldHTTP(),
				test.WithWorldHello(),
			)

			url := world.PathServerURL("http", "hello")

			_, _, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
			require.NoError(t, err)

			res, _, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
			require.NoError(t, err)
			require.Equal(t, http.StatusTooManyRequests, res.StatusCode)
			require.Equal(t, `"default";r=0;t=1`, res.Header.Get(http.RateLimitKey))
			require.Equal(t, `"default";q=1;w=1`, res.Header.Get(http.RateLimitPolicyKey))
		})
	}
}

func TestServerLimiterMatchesRoutePattern(t *testing.T) {
	cfg := test.NewLimiterConfig("user-agent", "1m", 2)
	cfg.Paths = map[string]limiter.PathConfig{"GET /users/{id}": {Tokens: new(uint64(1))}}
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldServerLimiter(cfg),
		test.WithWorldHTTP(),
		test.WithWorldHello(),
	)
	world.HandleRoute("GET /users/{id}", http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		_, _ = res.Write([]byte(req.PathValue("id")))
	}))
	world.Start()

	res, body, err := world.GetBody(t.Context(), world.PathServerURL("http", "users/123"), http.Header{})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "123", body)
	require.Equal(t, `"default";q=1;w=60`, res.Header.Get(http.RateLimitPolicyKey))

	res, _, err = world.GetBody(t.Context(), world.PathServerURL("http", "users/456"), http.Header{})
	require.NoError(t, err)
	require.Equal(t, http.StatusTooManyRequests, res.StatusCode)
	require.NotEmpty(t, res.Header.Get(http.RetryAfterKey))

	res, _, err = world.GetBody(t.Context(), world.PathServerURL("http", "hello"), http.Header{})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, `"default";q=2;w=60`, res.Header.Get(http.RateLimitPolicyKey))
	require.Contains(t, res.Header.Get(http.RateLimitKey), `"default";r=1;`)
}

func TestServerLimiterSeparatesRouteMisses(t *testing.T) {
	for _, kind := range []string{"service-method", "transport-service-method"} {
		t.Run(kind, func(t *testing.T) {
			cfg := test.NewLimiterConfig(kind, "1m", 1)
			cfg.Paths = map[string]limiter.PathConfig{"/api/reports": {Tokens: new(uint64(2))}}
			world := test.NewWorld(t, test.WithWorldHTTP(), test.WithWorldServerLimiter(cfg),
				test.WithWorldToken(auth.JWT, nil, test.NewVerifier("test")),
				test.WithWorldAccessPolicy(t, "p, test, http:/api/reports, invoke\np, test, http:/api/users, invoke"))
			for _, path := range []string{"/api/reports", "/api/users"} {
				world.HandleRoute(path, http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
					res.WriteHeader(http.StatusNoContent)
				}), http.WithRouteAuth(auth.JWT))
			}
			world.Start()

			miss := world.PathServerURL("http", "api%2Freports")
			res, err := world.GetNoBody(t.Context(), miss, nil)
			require.NoError(t, err)
			require.Equal(t, http.StatusNotFound, res.StatusCode)
			require.Equal(t, `"default";q=1;w=60`, res.Header.Get(http.RateLimitPolicyKey))

			res, err = world.GetNoBody(t.Context(), miss, nil)
			require.NoError(t, err)
			require.Equal(t, http.StatusTooManyRequests, res.StatusCode)

			res, err = world.GetNoBody(t.Context(), world.PathServerURL("http", "api%2Fusers"), nil)
			require.NoError(t, err)
			require.Equal(t, http.StatusNotFound, res.StatusCode)

			header := http.Header{http.AuthorizationKey: {"Bearer test"}}
			for _, path := range []string{"api/reports", "api/users"} {
				res, err = world.GetNoBody(t.Context(), world.PathServerURL("http", path), header)
				require.NoError(t, err)
				require.Equal(t, http.StatusNoContent, res.StatusCode, path)
			}
		})
	}
}

func TestServerLimiterSetsRetryAfter(t *testing.T) {
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1h", 1)),
		test.WithWorldHTTP(),
		test.WithWorldHello(),
	)
	full, partial := world.MVCServer.NewViewPair("views/error.tmpl")
	require.True(t, world.MVCServer.Error(http.StatusTooManyRequests, func(ctx context.Context) (*mvc.View, *mvc.Error[any]) {
		meta.Response(ctx).Header().Set(http.CacheControlKey, "no-store")
		model := &mvc.Error[any]{Message: "Please wait"}
		if http.IsHTMX(meta.Request(ctx)) {
			return partial, model
		}
		return full, model
	}))
	world.Start()

	url := world.PathServerURL("http", "hello")
	res, body, err := world.GetBody(t.Context(), url, http.Header{})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "hello!", body)

	for _, tt := range []struct {
		name   string
		accept string
		hx     string
		html   bool
	}{
		{name: "browser", accept: "text/html,application/xhtml+xml", html: true},
		{name: "fragment", accept: "*/*", hx: "true", html: true},
		{name: "api", accept: media.JSON},
		{name: "wildcard", accept: "*/*", hx: "false"},
		{name: "no preference"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{http.AcceptKey: {tt.accept}, http.HXRequestKey: {tt.hx}}
			res, body, err := world.GetBody(t.Context(), url, header)
			require.NoError(t, err)
			require.Equal(t, http.StatusTooManyRequests, res.StatusCode)
			require.Contains(t, res.Header.Get(http.RateLimitKey), `"default";r=0;t=`)
			require.Equal(t, `"default";q=1;w=3600`, res.Header.Get(http.RateLimitPolicyKey))
			retryAfter, err := strconv.ParseUint(res.Header.Get(http.RetryAfterKey), 10, 64)
			require.NoError(t, err)
			require.Positive(t, retryAfter)
			require.LessOrEqual(t, retryAfter, uint64(3600))
			require.NotEmpty(t, res.Header.Get(http.RequestIDKey))
			require.Equal(t, "nosniff", res.Header.Get("X-Content-Type-Options"))
			require.Contains(t, res.Header.Values(http.VaryKey), http.AcceptKey)
			require.Contains(t, res.Header.Values(http.VaryKey), http.HXRequestKey)
			if !tt.html {
				require.Equal(t, "text/error; charset=utf-8", res.Header.Get(http.ContentTypeKey))
				require.Equal(t, "Too Many Requests", body)
				return
			}

			require.Equal(t, "text/html; charset=utf-8", res.Header.Get(http.ContentTypeKey))
			require.Equal(t, "no-store", res.Header.Get(http.CacheControlKey))
			require.Contains(t, body, "Please wait")
			if tt.hx == "true" {
				require.NotContains(t, body, "<!DOCTYPE html>")
			} else {
				require.Contains(t, body, "<!DOCTYPE html>")
			}
		})
	}
}

func TestServerLimiterDoesNotBypassApplicationMetricsPath(t *testing.T) {
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 0)),
		test.WithWorldHTTP(),
	)
	world.HandleRoute("GET /admin/metrics", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		_, _ = res.Write([]byte("secret"))
	}))
	world.Start()

	url := world.PathServerURL("http", "admin/metrics")
	_, _, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
	require.NoError(t, err)

	res, _, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusTooManyRequests, res.StatusCode)
	require.Equal(t, `"default";r=0;t=1`, res.Header.Get(http.RateLimitKey))
	require.Equal(t, `"default";q=1;w=1`, res.Header.Get(http.RateLimitPolicyKey))
}

func TestClientLimiterRejectsExcessRequests(t *testing.T) {
	keys := []struct {
		name string
		kind string
	}{
		{name: "limits by user agent", kind: "user-agent"},
		{name: "limits by IP address", kind: "ip"},
		{name: "limits by service method", kind: "service-method"},
		{name: "limits by transport service method", kind: "transport-service-method"},
	}

	for _, key := range keys {
		t.Run(key.name, func(t *testing.T) {
			world := test.NewStartedWorld(t,
				test.WithWorldTelemetry("otlp"),
				test.WithWorldClientLimiter(test.NewLimiterConfig(key.kind, "1s", 0)),
				test.WithWorldHTTP(),
				test.WithWorldHello(),
			)

			url := world.PathServerURL("http", "hello")

			_, _, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
			require.NoError(t, err)

			_, _, err = world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
			require.Error(t, err)
			require.Equal(t, http.StatusTooManyRequests, status.Code(err))
		})
	}
}

func TestClientLimiterRootPath(t *testing.T) {
	for _, tt := range []struct {
		name          string
		path          string
		defaultTokens uint64
		limited       bool
	}{
		{name: "bare URL and slash share the root quota", path: "/", defaultTokens: 2, limited: true},
		{name: "unrelated override preserves default service method keys", path: "/hello", defaultTokens: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := test.NewLimiterConfig("service-method", "1m", tt.defaultTokens)
			cfg.Paths = map[string]limiter.PathConfig{tt.path: {Tokens: new(uint64(1))}}
			world := test.NewWorld(t,
				test.WithWorldTelemetry("otlp"),
				test.WithWorldClientLimiter(cfg),
				test.WithWorldHTTP(),
				test.WithWorldHello(),
			)
			world.HandleRoute("GET /{$}", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
				res.WriteHeader(http.StatusNoContent)
			}))
			world.Start()

			url := world.ServerURL("http")
			res, err := world.GetNoBody(t.Context(), url, http.Header{})
			require.NoError(t, err)
			require.Equal(t, http.StatusNoContent, res.StatusCode)

			res, err = world.GetNoBody(t.Context(), url+"/", http.Header{})
			if tt.limited {
				require.Error(t, err)
				require.True(t, status.IsLocalError(err))
				require.Equal(t, http.StatusTooManyRequests, status.Code(err))

				res, err = world.GetNoBody(t.Context(), world.PathServerURL("http", "hello"), http.Header{})
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, res.StatusCode)
				return
			}

			require.NoError(t, err)
			require.Equal(t, http.StatusNoContent, res.StatusCode)
		})
	}
}

func TestServerLimiterUsesVerifiedUserID(t *testing.T) {
	world := test.NewWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-id", "1s", 0)),
		test.WithWorldToken(auth.JWT, &test.SequenceGenerator{}, test.AcceptingVerifier{}),
		test.WithWorldAccessPolicy(t, "p, test, http:GET /hello, invoke"),
		test.WithWorldHTTP(),
	)
	world.HandleHello(http.WithRouteAuth(auth.JWT))
	world.Start()

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "hello!", body)

	res, body, err = world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusTooManyRequests, res.StatusCode)
	require.Equal(t, http.StatusText(http.StatusTooManyRequests), body)
}

func TestServerClosedLimiter(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 100)),
		test.WithWorldHTTP(),
		test.WithWorldHello(),
	)

	err := world.Server.HTTPLimiter.Close(t.Context())
	require.NoError(t, err)

	url := world.PathServerURL("http", "hello")

	res, _, err := world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, res.StatusCode)
}

func TestClientClosedLimiter(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldClientLimiter(test.NewLimiterConfig("user-agent", "1s", 100)),
		test.WithWorldHTTP(),
		test.WithWorldHello(),
	)

	url := world.PathServerURL("http", "hello")

	err := world.Client.HTTPLimiter.Close(t.Context())
	require.NoError(t, err)

	_, _, err = world.ResponseWithBody(t.Context(), url, http.MethodGet, http.Header{}, http.NoBody)
	require.Error(t, err)
	require.Equal(t, http.StatusInternalServerError, status.Code(err))
}

func TestServerLimiterSharesQuotaBetweenSessionAndJWT(t *testing.T) {
	jwt := token.NewToken(test.NewToken(), auth.JWT, test.FS, uuid.NewGenerator(), test.Name)
	signed, err := jwt.Generate("GET /hello", "user:alice")
	require.NoError(t, err)
	bearer := http.Header{http.AuthorizationKey: {"Bearer " + string(signed)}}

	world := test.NewSessionWorld(t, test.NewSessionConfig(t, "ttlcache"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-id", "1m", 2)),
		test.WithWorldToken(auth.JWT, nil, jwt),
		test.WithWorldAccessPolicy(t, "p, user:alice, http:GET /me, invoke\np, user:alice, http:GET /hello, invoke"))
	world.HandleHello(http.WithRouteAuth(auth.JWT))

	// The proof and login requests exhaust the anonymous quota.
	anonymous := world.SessionProof()
	cookie := world.LoginWithProof(anonymous)

	// Run in order. Alice gets two requests across both credentials.
	for _, step := range []struct {
		name, path string
		header     http.Header
		status     int
		rateLimit  bool
	}{
		{"anonymous quota exhausted", "csrf", nil, http.StatusTooManyRequests, true},
		{"first request by JWT", "hello", bearer, http.StatusOK, true},
		{"second request by session", "me", cookie, http.StatusOK, true},
		{"session quota exhausted", "me", cookie, http.StatusTooManyRequests, true},
		{"JWT quota exhausted", "hello", bearer, http.StatusTooManyRequests, true},
		{"missing cookie rejected before limiting", "me", nil, http.StatusUnauthorized, false},
	} {
		res, err := world.GetNoBody(t.Context(), world.PathServerURL("https", step.path), step.header)
		require.NoError(t, err, step.name)
		require.Equal(t, step.status, res.StatusCode, step.name)
		require.Equal(t, step.rateLimit, res.Header.Get(http.RateLimitKey) != "", step.name)
	}
}
