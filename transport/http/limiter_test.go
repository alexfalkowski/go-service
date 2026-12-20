package http_test

import (
	"strconv"
	"testing"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/media"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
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

func TestServerLimiterUsesVerifiedUserID(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-id", "1s", 0)),
		test.WithWorldToken(&test.SequenceGenerator{}, test.AcceptingVerifier{}),
		test.WithWorldHTTP(),
		test.WithWorldHello(),
	)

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
