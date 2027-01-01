package http_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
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
				test.RequireSession(t, world, cookie, http.StatusOK)
			})

			restarted := test.NewSessionWorld(t, cfg, test.WithWorldCacheConfig(nil))
			require.Nil(t, restarted.Cache)
			test.RequireSession(t, restarted, cookie, tt.afterRestart)
			test.RequireSession(t, restarted, restarted.Login(), http.StatusOK)
		})
	}
}

func TestRedisSessionAcrossServers(t *testing.T) {
	cfg := test.NewSessionConfig(t, "redis")
	first := test.NewSessionWorld(t, cfg, test.WithWorldCacheConfig(nil))
	second := test.NewSessionWorld(t, cfg, test.WithWorldCacheConfig(nil))

	preSession := first.SessionProof()
	test.RequireSession(t, second, preSession, http.StatusUnauthorized)
	cookie := second.LoginWithProof(preSession)

	res, _ := test.SessionRequest(t, first, http.MethodPost, "login", preSession)
	require.Equal(t, http.StatusUnauthorized, res.StatusCode, "login must invalidate the pre-session cookie")

	for _, world := range []*test.World{first, second} {
		test.RequireSession(t, world, cookie, http.StatusOK)
		res, body := test.SessionRequest(t, world, http.MethodPut, "me", cookie)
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
	res, _ := test.SessionRequest(t, second, http.MethodPost, "logout", cookie)
	require.Equal(t, http.StatusNoContent, res.StatusCode)
	require.NoError(t, <-done)
	require.Contains(t, []int{http.StatusOK, http.StatusUnauthorized}, read.StatusCode)

	test.RequireSession(t, first, cookie, http.StatusUnauthorized)
	test.RequireSession(t, second, cookie, http.StatusUnauthorized)
}

func TestRedisSessionFollowsLoadedAccounts(t *testing.T) {
	cfg := test.NewSessionConfig(t, "redis")
	original := test.NewSessionWorld(t, cfg)
	cookie := original.Login()
	t.Setenv("CHANGED_USERS", "alice:"+test.PasswordHash(t, "changed"))
	t.Setenv("EMPTY_USERS", "")

	for _, tt := range []struct {
		name   string
		source string
		status int
	}{
		{"unchanged", cfg.Users.Source, http.StatusOK},
		{"password changed", "env:CHANGED_USERS", http.StatusUnauthorized},
		{"account removed", "env:EMPTY_USERS", http.StatusUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			updated := *cfg
			updated.Users.Source = tt.source
			test.RequireSession(t, test.NewSessionWorld(t, &updated), cookie, tt.status)
			test.RequireSession(t, original, cookie, http.StatusOK)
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
			if !strings.IsEmpty(tt.proof) {
				header.Set("X-Csrf-Token", tt.proof)
			}
			res, _ := test.SessionRequest(t, world, tt.method, tt.path, header)
			require.Equal(t, http.StatusForbidden, res.StatusCode)
			require.Empty(t, res.Cookies())
		})
	}

	test.RequireSession(t, world, signedIn, http.StatusOK)
	test.RequireSession(t, world, world.LoginWithProof(preSession), http.StatusOK)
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
			res, _ := test.SessionRequest(t, world, tt.method, tt.path, tt.header)
			require.Equal(t, tt.status, res.StatusCode)
			require.Empty(t, res.Cookies())
		})
	}
	test.RequireSession(t, healthy, signedIn, http.StatusOK)
}
