package test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/config"
	"github.com/alexfalkowski/go-service/v4/crypto/bcrypt"
	"github.com/alexfalkowski/go-service/v4/flag"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/stretchr/testify/require"
)

// SessionRedisURL keeps session tests separate from application cache flushes.
const SessionRedisURL = "redis://localhost:6379/15"

// PasswordHash hashes a test password with the service's bcrypt signer.
func PasswordHash(tb testing.TB, password string) string {
	tb.Helper()
	hash, err := bcrypt.NewSigner().Sign(strings.Bytes(password))
	require.NoError(tb, err)
	return bytes.String(hash)
}

// NewSessionConfig configures Alice with a dedicated memory or Redis store.
func NewSessionConfig(tb testing.TB, kind string) *session.Config {
	tb.Helper()
	set := flag.NewFlagSet("test")
	set.AddConfig(FilePath("configs/session.config.yaml"))
	service, err := config.NewConfig[config.Config](NewDecoder(set), Validator)
	require.NoError(tb, err)

	cfg := service.Transport.HTTP.Session
	cfg.Users.Source = FilePath("secrets/users.htpasswd")
	cfg.Store.Kind = kind
	if kind == "redis" {
		cfg.Store.Options = map[string]any{"url": SessionRedisURL}
	}
	return cfg
}

// NewRedisSessionDriver starts a Redis session driver and closes it during test cleanup.
func NewRedisSessionDriver(tb testing.TB, url string) driver.Driver {
	tb.Helper()
	lc := signaltest.NewLifecycle(tb)
	d, err := newSessionDriver(lc, &driver.Config{
		Kind:    "redis",
		Options: map[string]any{"url": url},
	}, nil)
	require.NoError(tb, err)
	tb.Cleanup(lc.RequireStop)
	lc.RequireStart()
	return d
}

// NewSessionManagerParams builds the dependencies used by test servers and session tests.
func NewSessionManagerParams(lc signal.Lifecycle, cfg *session.Config, log *logger.Logger) (session.ManagerParams, error) {
	if !cfg.IsEnabled() {
		return session.ManagerParams{}, nil
	}
	users, err := user.NewProvider(FS, &cfg.Users)
	if err != nil {
		return session.ManagerParams{}, err
	}
	d, err := newSessionDriver(lc, cfg.Store, log)
	if err != nil {
		return session.ManagerParams{}, err
	}
	return session.ManagerParams{
		Config: cfg, Driver: d, Generator: Rand,
		Users: users, Verifier: user.NewVerifier(users, bcrypt.NewSigner()),
	}, nil
}

func newSessionDriver(lc signal.Lifecycle, cfg *driver.Config, log *logger.Logger) (driver.Driver, error) {
	return driver.NewDriver(driver.DriverParams{
		Lifecycle: lc,
		FS:        FS,
		Config:    cfg,
		Logger:    log,
	})
}

// WithWorldSession configures the HTTPS test server with a browser session store.
func WithWorldSession(cfg *session.Config) WorldOption {
	return worldOptionFunc(func(o *options) {
		WithWorldHTTP().apply(o)
		WithWorldSecure().apply(o)
		o.transport = NewSecureTransportConfig()
		o.transport.HTTP.Session = cfg
	})
}

// NewSessionWorld starts an HTTPS server with login, logout and protected /me routes.
// Options can override the default policy granting Alice access to /me.
func NewSessionWorld(tb testing.TB, cfg *session.Config, opts ...WorldOption) *World {
	tb.Helper()
	defaults := []WorldOption{
		WithWorldSession(cfg),
		WithWorldAccessPolicy(tb, "session-me.csv"),
	}
	world := NewWorld(tb, slices.Concat(defaults, opts)...)
	world.HandleRoute("GET /csrf", http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		proof, err := world.Sessions.CSRF(res, req)
		writeSessionProof(res, req, proof, err)
	}))
	world.HandleRoute("POST /login", http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		proof, err := world.Sessions.Login(res, req, "alice", "password")
		writeSessionProof(res, req, proof, err)
	}))
	world.HandleRoute("POST /logout", http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		if err := world.Sessions.Logout(res, req); err != nil {
			_ = status.WriteError(req.Context(), res, err)
			return
		}
		res.WriteHeader(http.StatusNoContent)
	}))

	me := http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		_ = status.WriteText(res, meta.UserID(req.Context()).Value())
	})
	world.HandleRoute("GET /me", me, http.WithRouteAuth(auth.Session, "profile:read"))
	world.HandleRoute("PUT /me", me, http.WithRouteAuth(auth.Session, "profile:update"))
	return world.Start()
}

// SessionRequest sends a request to a session route over HTTPS.
func SessionRequest(tb testing.TB, w *World, method, path string, header http.Header) (*http.Response, string) {
	tb.Helper()
	res, body, err := w.ResponseWithBody(tb.Context(), w.PathServerURL("https", path), method, header, http.NoBody)
	require.NoError(tb, err)
	return res, body
}

// RequireSession checks whether the cookie grants Alice access to her profile.
func RequireSession(tb testing.TB, w *World, header http.Header, code int) {
	tb.Helper()
	res, body := SessionRequest(tb, w, http.MethodGet, "me", header)
	require.Equal(tb, code, res.StatusCode)
	if code == http.StatusOK {
		require.Equal(tb, "user:alice", body)
	}
}

// SessionProof fetches the pre-session cookie and CSRF proof needed for login.
func (w *World) SessionProof() http.Header {
	w.t.Helper()
	res, proof := SessionRequest(w.t, w, http.MethodGet, "csrf", nil)
	return sessionHeaders(w.t, res, proof)
}

// Login starts a browser session and signs Alice in.
func (w *World) Login() http.Header {
	w.t.Helper()
	return w.LoginWithProof(w.SessionProof())
}

// LoginWithProof signs Alice in and checks that both the cookie and proof rotate.
func (w *World) LoginWithProof(preSession http.Header) http.Header {
	w.t.Helper()
	res, proof := SessionRequest(w.t, w, http.MethodPost, "login", preSession)
	header := sessionHeaders(w.t, res, proof)
	requireSessionRotation(w.t, preSession, header)
	return header
}

func requireSessionRotation(tb testing.TB, before, after http.Header) {
	tb.Helper()
	require.NotEqual(tb, before.Get("X-Csrf-Token"), after.Get("X-Csrf-Token"))
	require.NotEqual(tb, before.Get("Cookie"), after.Get("Cookie"))
}

// RequireSessionCookie checks the attributes of the single session cookie in a recorded response.
func RequireSessionCookie(tb testing.TB, recorder *httptest.ResponseRecorder) *http.Cookie {
	tb.Helper()

	response := recorder.Result()
	tb.Cleanup(func() {
		require.NoError(tb, response.Body.Close())
	})
	cookies := response.Cookies()
	require.Len(tb, cookies, 1)

	cookie := cookies[0]
	require.Equal(tb, "__Host-session", cookie.Name)
	require.Equal(tb, "/", cookie.Path)
	require.Empty(tb, cookie.Domain)
	require.True(tb, cookie.Secure)
	require.True(tb, cookie.HttpOnly)
	require.Equal(tb, http.SameSiteLaxMode, cookie.SameSite)
	return cookie
}

func sessionHeaders(tb testing.TB, res *http.Response, proof string) http.Header {
	tb.Helper()
	require.Equal(tb, http.StatusOK, res.StatusCode)
	require.NotEmpty(tb, proof)
	return http.Header{"Cookie": {SessionCookie(tb, res)}, "X-Csrf-Token": {proof}}
}

// SessionCookie returns the request cookie set by a session response.
func SessionCookie(tb testing.TB, res *http.Response) string {
	tb.Helper()
	cookies := res.Cookies()
	require.Len(tb, cookies, 1)
	require.Equal(tb, "__Host-session", cookies[0].Name)
	return cookies[0].Name + "=" + cookies[0].Value
}

func writeSessionProof(res http.ResponseWriter, req *http.Request, proof string, err error) {
	if err != nil {
		_ = status.WriteError(req.Context(), res, err)
		return
	}
	_ = status.WriteText(res, proof)
}
