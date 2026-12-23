package http_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/id/uuid"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/media"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/token"
	"github.com/alexfalkowski/go-service/v3/token/access"
	"github.com/alexfalkowski/go-service/v3/token/errors"
	httptoken "github.com/alexfalkowski/go-service/v3/transport/http/token"
	"github.com/stretchr/testify/require"
)

func TestUnaryHandlerAuthenticatesSupportedToken(t *testing.T) {
	for _, kind := range []string{"jwt", "paseto"} {
		t.Run(kind, func(t *testing.T) {
			cfg := test.NewToken(kind)
			gen := uuid.NewGenerator()
			tkn := httptoken.NewToken(httptoken.TokenParams{Config: cfg, FS: test.FS, ID: gen, Name: test.Name})

			world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(httptoken.NewGenerator(tkn), tkn), test.WithWorldHTTP())

			world.RPCServer.Route("/hello", test.SuccessSayHello)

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

	for _, kind := range []string{"opaque", "jwt", "paseto"} {
		t.Run(kind, func(t *testing.T) {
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
	tkn := httptoken.NewToken(httptoken.TokenParams{Config: cfg, FS: test.FS, Name: "client"})
	world := test.NewWorld(t, test.WithWorldHTTP(), test.WithWorldOpaqueTokens(t, httptoken.NewGenerator(tkn)))
	world.HandleRoute("GET /reports", http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		_, _ = res.Write([]byte(meta.UserID(req.Context()).Value()))
	}))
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
	world.HandleRoute("GET /reports", handler)
	world.HandleRoute("GET /reports/{id}", handler)
	world.HandleRoute("GET /public", handler, http.WithRouteUnauthenticated())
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
		{"protected wildcard", "reports/42", strings.Empty, http.StatusUnauthorized, "http: unauthorized"},
		{"unknown route with invalid token", "missing", test.OpaqueToken("invalid"), http.StatusNotFound, "http: not found"},
		{"unknown route", "missing", test.OpaqueToken("reports"), http.StatusNotFound, "http: not found"},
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

func TestUnaryHandlerRejectsUnknownTokenKind(t *testing.T) {
	cfg := test.NewToken("none")
	tkn := token.NewToken(cfg, test.FS, nil, test.Name)

	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(test.NewGenerator("test", nil), tkn), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello)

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
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(test.NewGenerator("test", nil), test.NewVerifier("test")), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello)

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
	controller, err := access.NewController(&access.Config{
		Model:  test.FilePath("configs/rbac.conf"),
		Policy: "p, " + test.UserID.String() + ", http:POST /other, invoke",
	}, test.FS)
	require.NoError(t, err)

	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldToken(test.NewGenerator("test", nil), test.NewVerifier("test")),
		test.WithWorldAccessController(controller),
		test.WithWorldHTTP(),
	)

	world.RPCServer.Route("/hello", test.SuccessSayHello)

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)

	url := world.PathServerURL("http", "hello")

	res, body, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusForbidden, res.StatusCode)
	require.Equal(t, "http: forbidden", body)
}

func TestAuthDoesNotBypassApplicationMetricsPath(t *testing.T) {
	world := test.NewWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(nil, test.NewVerifier("test")), test.WithWorldHTTP())

	world.HandleRoute("GET /admin/metrics", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		_, _ = res.Write([]byte("secret"))
	}))
	world.Start()

	res, body, err := world.ResponseWithBody(t.Context(), world.PathServerURL("http", "admin/metrics"), http.MethodGet, http.Header{}, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode)
	require.Equal(t, "http: unauthorized", body)
}

func TestRejectsInvalidAuthUnary(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	verifier := token.NewToken(test.NewToken("paseto"), test.FS, uuid.NewGenerator(), test.Name)
	generator := test.NewGenerator("secret-header.secret-claims.signature", nil)
	world := test.NewStartedWorld(t, test.WithWorldLogger(log), test.WithWorldToken(generator, verifier), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello)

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
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(nil, test.NewVerifier("test")), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello)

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
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(nil, test.NewVerifier("test")), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello)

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
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(test.NewGenerator(strings.Empty, nil), test.NewVerifier("test")), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello)

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)
	header.Set(http.RequestIDKey, "test")

	url := world.PathServerURL("http", "hello")

	_, _, err := world.ResponseWithBody(t.Context(), url, http.MethodPost, header, bytes.NewBufferString(`{"name":"test"}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "authorization is invalid")
}

func TestUnaryHandlerRejectsMissingClientAuthentication(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldToken(nil, test.NewVerifier("test")), test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello)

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
		test.WithWorldToken(test.NewGenerator(strings.Empty, test.ErrGenerate), test.NewVerifier("test")),
		test.WithWorldHTTP())

	world.RPCServer.Route("/hello", test.SuccessSayHello)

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
		test.WithWorldToken(test.NewGenerator(strings.Empty, test.ErrGenerate), test.NewVerifier("test")),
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

func newMixedAuthWorld(t *testing.T, kind string) *test.World {
	t.Helper()

	var auth test.WorldOption
	if kind == "opaque" {
		auth = test.WithWorldOpaqueTokens(t, nil)
	} else {
		auth = test.WithWorldToken(nil, token.NewToken(test.NewToken(kind), test.FS, uuid.NewGenerator(), test.Name))
	}

	world := test.NewWorld(t, test.WithWorldHTTP(clearPatternHandler{}, &test.HeaderHandler{}), auth,
		test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 100)),
	)
	world.RPCServer.Route("/hello", test.SuccessSayHello)

	page := world.MVCServer.NewFullView("views/hello.tmpl")
	world.MVCServer.Get("/public", mvc.Action[test.Page]{
		Handle: func(context.Context) (*mvc.View, *test.Page, error) {
			return page, &test.Model, nil
		},
	}, mvc.WithRouteUnauthenticated())

	view := world.MVCServer.NewFullView("views/error.tmpl")
	world.MVCServer.Error(http.StatusNotFound, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Missing page"}
	})
	world.MVCServer.Error(http.StatusMethodNotAllowed, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Choose another method"}
	})

	return world.Start()
}

type clearPatternHandler struct{}

func (clearPatternHandler) ServeHTTP(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	req.Pattern = strings.Empty
	next(res, req)
}
