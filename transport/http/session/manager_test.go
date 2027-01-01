package session_test

import (
	"net/http/httptest"
	"testing"
	"testing/synctest"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	"github.com/stretchr/testify/require"
)

const (
	idleTimeout = 10 * time.Second
	lifetime    = 25 * time.Second
	password    = "password"
)

func TestManagerRenewsIdleTimeoutUntilAbsoluteDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		params := newManagerParams(t, 1)
		driver := &sessionDriver{Driver: params.Driver}
		params.Driver = driver
		manager := session.NewManager(params)
		cookie, proof := login(t, manager)
		start := time.Now()

		// Each success renews the ten-second idle window until the fixed lifetime.
		for _, step := range []struct {
			at, expiresAt time.Duration
			method, proof string
		}{
			{9 * time.Second, 19 * time.Second, http.MethodGet, ""},
			{18 * time.Second, lifetime, http.MethodPost, proof},
			{lifetime - time.Nanosecond, lifetime, http.MethodGet, ""},
		} {
			time.Sleep(step.at - time.Since(start))
			reads := 0
			driver.afterGet = func() { reads++ }
			subject, token, err := manager.Verify(request(t, step.method, cookie, step.proof))
			require.NoError(t, err, "at %s", step.at)
			require.Equal(t, 1, reads)
			require.Equal(t, proof, token)
			require.Equal(t, "user:alice", subject)
			require.Equal(t, step.expiresAt.Duration(), driver.deadline.Sub(start), "renewal at %s", step.at)
		}

		time.Sleep(time.Nanosecond)
		_, _, err := manager.Verify(request(t, http.MethodGet, cookie, ""))
		require.Equal(t, http.StatusUnauthorized, status.Code(err))

		// The expired login must free the only slot for a new pre-session.
		time.Sleep(time.Nanosecond)
		startSession(t, manager)
	})
}

func TestManagerDoesNotRenewRejectedOrPassiveRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := session.NewManager(newManagerParams(t, 1))
		cookie, proof := login(t, manager)
		time.Sleep(idleTimeout - time.Second)

		recorder := httptest.NewRecorder()
		for _, tt := range []struct{ name, proof string }{
			{"missing proof", ""},
			{"wrong proof", "invalid"},
		} {
			req := request(t, http.MethodPost, cookie, tt.proof)
			_, err := manager.Login(recorder, req, "alice", password)
			require.Equal(t, http.StatusForbidden, status.Code(err), "login with %s", tt.name)
			err = manager.Logout(recorder, req)
			require.Equal(t, http.StatusForbidden, status.Code(err), "logout with %s", tt.name)
			subject, token, err := manager.Verify(req)
			require.Equal(t, http.StatusForbidden, status.Code(err), "write with %s", tt.name)
			require.Empty(t, subject)
			require.Empty(t, token)
		}

		_, err := manager.Login(recorder, request(t, http.MethodPost, cookie, proof), "alice", "wrong")
		require.Equal(t, http.StatusUnauthorized, status.Code(err))
		current, err := manager.CSRF(recorder, request(t, http.MethodGet, cookie, ""))
		require.NoError(t, err)
		require.Equal(t, proof, current)
		require.Empty(t, recorder.Header().Values("Set-Cookie"))

		// The original idle deadline still applies.
		time.Sleep(time.Second + time.Nanosecond)
		_, _, err = manager.Verify(request(t, http.MethodGet, cookie, ""))
		require.Equal(t, http.StatusUnauthorized, status.Code(err))
		startSession(t, manager)
	})
}

func TestManagerRotatesAndClearsSecureCookie(t *testing.T) {
	manager := session.NewManager(newManagerParams(t, 0))
	preSession, proof := startSession(t, manager)
	require.Equal(t, 0, preSession.MaxAge)

	recorder := httptest.NewRecorder()
	newProof, err := manager.Login(recorder, request(t, http.MethodPost, preSession, proof), "alice", password)
	require.NoError(t, err)
	require.NotEmpty(t, newProof)
	require.NotEqual(t, proof, newProof)
	authenticated := test.RequireSessionCookie(t, recorder)
	require.Equal(t, 0, authenticated.MaxAge)
	require.NotEmpty(t, authenticated.Value)
	require.NotEqual(t, preSession.Value, authenticated.Value)

	recorder = httptest.NewRecorder()
	err = manager.Logout(recorder, request(t, http.MethodPost, authenticated, newProof))
	require.NoError(t, err)
	cleared := test.RequireSessionCookie(t, recorder)
	require.Negative(t, cleared.MaxAge)
	require.Empty(t, cleared.Value)

	_, _, err = manager.Verify(request(t, http.MethodGet, authenticated, ""))
	require.Equal(t, http.StatusUnauthorized, status.Code(err))
}

func TestManagerRejectsConcurrentLoginWithSameCookie(t *testing.T) {
	params := newManagerParams(t, 0)
	other := session.NewManager(params)
	preSession, proof := startSession(t, other)
	winner := httptest.NewRecorder()

	// The other login completes after this request reads the same pre-session.
	params.Driver = &sessionDriver{Driver: params.Driver, afterGet: func() {
		_, err := other.Login(winner, request(t, http.MethodPost, preSession, proof), "alice", password)
		require.NoError(t, err)
	}}
	loser := httptest.NewRecorder()
	newProof, err := session.NewManager(params).Login(loser, request(t, http.MethodPost, preSession, proof), "alice", password)
	require.Equal(t, http.StatusUnauthorized, status.Code(err))
	require.Empty(t, newProof)
	require.Empty(t, loser.Header().Values("Set-Cookie"))

	cookie := test.RequireSessionCookie(t, winner)
	subject, _, err := other.Verify(request(t, http.MethodGet, cookie, ""))
	require.NoError(t, err)
	require.Equal(t, "user:alice", subject)
}

func TestManagerRejectsRenewalAfterLogout(t *testing.T) {
	params := newManagerParams(t, 0)
	other := session.NewManager(params)
	cookie, proof := login(t, other)
	params.Driver = &sessionDriver{Driver: params.Driver, afterGet: func() {
		err := other.Logout(httptest.NewRecorder(), request(t, http.MethodPost, cookie, proof))
		require.NoError(t, err)
	}}

	for _, manager := range []*session.Manager{session.NewManager(params), other} {
		subject, token, err := manager.Verify(request(t, http.MethodGet, cookie, ""))
		require.Equal(t, http.StatusUnauthorized, status.Code(err))
		require.Empty(t, subject)
		require.Empty(t, token)
	}
}

func TestManagerRejectsUnconfirmedLogout(t *testing.T) {
	params := newManagerParams(t, 0)
	other := session.NewManager(params)
	cookie, proof := login(t, other)
	params.Driver = &sessionDriver{Driver: params.Driver, deleteErr: errors.New("read-only store")}

	recorder := httptest.NewRecorder()
	err := session.NewManager(params).Logout(recorder, request(t, http.MethodPost, cookie, proof))
	require.Equal(t, http.StatusServiceUnavailable, status.Code(err))
	require.Empty(t, recorder.Header().Values("Set-Cookie"))
	subject, token, err := other.Verify(request(t, http.MethodGet, cookie, ""))
	require.NoError(t, err)
	require.Equal(t, "user:alice", subject)
	require.Equal(t, proof, token)
}

func TestManagerRejectsRenewalAfterRequestDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		params := newManagerParams(t, 0)
		params.Driver = &sessionDriver{Driver: params.Driver, afterRefresh: func() {
			time.Sleep(2 * time.Second)
		}}
		manager := session.NewManager(params)
		cookie, _ := login(t, manager)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		subject, token, err := manager.Verify(request(t, http.MethodGet, cookie, "").WithContext(ctx))
		require.Equal(t, http.StatusServiceUnavailable, status.Code(err))
		require.Empty(t, subject)
		require.Empty(t, token)
	})
}

func TestManagerRejectsDuplicateCredentials(t *testing.T) {
	manager := session.NewManager(newManagerParams(t, 0))
	cookie, proof := login(t, manager)

	duplicateCookie := request(t, http.MethodGet, cookie, "")
	duplicateCookie.AddCookie(cookie)
	_, _, err := manager.Verify(duplicateCookie)
	require.Equal(t, http.StatusUnauthorized, status.Code(err))

	duplicateProof := request(t, http.MethodPost, cookie, proof)
	duplicateProof.Header.Add("X-Csrf-Token", proof)
	_, _, err = manager.Verify(duplicateProof)
	require.Equal(t, http.StatusForbidden, status.Code(err))
}

func TestManagerUsesBoundedMemoryStore(t *testing.T) {
	manager := session.NewManager(newManagerParams(t, 2))
	first, _ := login(t, manager)
	preSession, proof := startSession(t, manager)
	for range 3 {
		startSession(t, manager)
	}

	subject, _, err := manager.Verify(request(t, http.MethodGet, first, ""))
	require.NoError(t, err)
	require.Equal(t, "user:alice", subject)

	_, err = manager.Login(httptest.NewRecorder(), request(t, http.MethodPost, preSession, proof), "alice", password)
	require.Equal(t, http.StatusUnauthorized, status.Code(err))

	second, _ := login(t, manager)
	recorder := httptest.NewRecorder()
	_, err = manager.CSRF(recorder, request(t, http.MethodGet, nil, ""))
	require.Equal(t, http.StatusServiceUnavailable, status.Code(err))
	require.Empty(t, recorder.Header().Values("Set-Cookie"))

	for _, cookie := range []*http.Cookie{first, second} {
		subject, _, err = manager.Verify(request(t, http.MethodGet, cookie, ""))
		require.NoError(t, err)
		require.Equal(t, "user:alice", subject)
	}
}

func TestManagerReusesSingleSlotAfterLogout(t *testing.T) {
	manager := session.NewManager(newManagerParams(t, 1))
	cookie, proof := login(t, manager)
	recorder := httptest.NewRecorder()
	_, err := manager.CSRF(recorder, request(t, http.MethodGet, nil, ""))
	require.Equal(t, http.StatusServiceUnavailable, status.Code(err))
	require.Empty(t, recorder.Header().Values("Set-Cookie"))

	current, err := manager.CSRF(recorder, request(t, http.MethodGet, cookie, ""))
	require.NoError(t, err)
	require.Equal(t, proof, current)
	require.NoError(t, manager.Logout(httptest.NewRecorder(), request(t, http.MethodPost, cookie, proof)))
	startSession(t, manager)
}

func newManagerParams(t *testing.T, maxEntries int) session.ManagerParams {
	t.Helper()

	cfg := test.NewSessionConfig(t, "ttlcache")
	cfg.Store.MaxEntries = maxEntries
	cfg.IdleTimeout = idleTimeout
	cfg.Lifetime = lifetime

	params, err := test.NewSessionManagerParams(test.NoopLifecycle{}, cfg, nil)
	require.NoError(t, err)
	return params
}

func request(t *testing.T, method string, cookie *http.Cookie, proof string) *http.Request {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), method, "https://example.com", http.NoBody)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if !strings.IsEmpty(proof) {
		req.Header.Set("X-Csrf-Token", proof)
	}
	return req
}

func startSession(t *testing.T, manager *session.Manager) (*http.Cookie, string) {
	t.Helper()

	recorder := httptest.NewRecorder()
	proof, err := manager.CSRF(recorder, request(t, http.MethodGet, nil, ""))
	require.NoError(t, err)
	require.NotEmpty(t, proof)

	cookie := test.RequireSessionCookie(t, recorder)
	require.NotEmpty(t, cookie.Value)
	return cookie, proof
}

func login(t *testing.T, manager *session.Manager) (*http.Cookie, string) {
	t.Helper()

	cookie, proof := startSession(t, manager)
	recorder := httptest.NewRecorder()
	newProof, err := manager.Login(recorder, request(t, http.MethodPost, cookie, proof), "alice", password)
	require.NoError(t, err)

	return test.RequireSessionCookie(t, recorder), newProof
}

type sessionDriver struct {
	driver.Driver
	deleteErr    error
	afterGet     func()
	afterRefresh func()
	deadline     time.Time
}

// Get lets another request finish after the store returns a live session.
func (d *sessionDriver) Get(ctx context.Context, key string) (string, error) {
	value, err := d.Driver.Get(ctx, key)
	if err == nil && d.afterGet != nil {
		d.afterGet()
	}
	return value, err
}

// Delete can fail while the store still accepts reads.
func (d *sessionDriver) Delete(ctx context.Context, key string) error {
	if d.deleteErr != nil {
		return d.deleteErr
	}
	return d.Driver.Delete(ctx, key)
}

// Refresh records the requested expiry and can delay the store's reply.
func (d *sessionDriver) Refresh(ctx context.Context, key string, deadline time.Time) error {
	d.deadline = deadline
	err := d.Driver.Refresh(ctx, key, deadline)
	if d.afterRefresh != nil {
		d.afterRefresh()
	}
	return err
}
