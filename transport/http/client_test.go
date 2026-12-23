package http_test

import (
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	tls "github.com/alexfalkowski/go-service/v3/crypto/tls/config"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/rest"
	"github.com/alexfalkowski/go-service/v3/net/http/rpc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/time"
	transporthttp "github.com/alexfalkowski/go-service/v3/transport/http"
	"github.com/alexfalkowski/go-service/v3/transport/http/breaker"
	httplimiter "github.com/alexfalkowski/go-service/v3/transport/http/limiter"
	httpretry "github.com/alexfalkowski/go-service/v3/transport/http/retry"
	"github.com/alexfalkowski/go-service/v3/transport/limiter"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/require"
)

func TestNewClientSharesCookiesAndInstrumentation(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)

	rt := test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		res := test.ResponseWithStatus(http.StatusNoContent)
		if req.Method == http.MethodGet {
			res.Header.Set("Set-Cookie", "locale=de; Path=/")
		} else {
			require.Equal(t, "locale=de", req.Header.Get("Cookie"))
		}
		return res, nil
	})
	conn, err := transporthttp.NewClient(
		transporthttp.WithClientRoundTripper(rt),
		transporthttp.WithClientTimeout(time.Minute),
	)
	require.NoError(t, err)
	require.Equal(t, time.Minute.Duration(), conn.Timeout)
	conn.Jar = jar

	restClient := rest.NewClient(conn, test.ClientContent)
	rpcClient := rpc.NewClient("https://example.com", conn, test.ClientContent)
	require.NoError(t, restClient.Get(t.Context(), "https://example.com/users", rest.Options{}))
	require.NoError(t, rpcClient.Post(t.Context(), "/greet.v1.Greeter/SayHello", &test.Request{}, &test.Response{}))

	spans := exporter.Spans()
	require.Len(t, spans, 2)
	require.Equal(t, "GET https://example.com/users", spans[0].Name())
	require.Equal(t, "POST /greet.v1.Greeter/SayHello", spans[1].Name())
}

func TestNewClientLoadsCAFromSuppliedFS(t *testing.T) {
	transporthttp.Register(nil)
	t.Cleanup(func() { transporthttp.Register(test.FS) })

	const caPath = "client-ca.pem"
	fs := &os.FS{VFS: memfs.New()}
	cfg := &tls.Config{CA: "file:" + caPath}

	_, err := transporthttp.NewClient(transporthttp.WithClientTLS(cfg), transporthttp.WithClientFS(fs))
	require.ErrorIs(t, err, io.ErrNotExist)

	ca, err := test.FS.ReadFile(test.Path("certs/rootCA.pem"))
	require.NoError(t, err)
	require.NoError(t, fs.WriteFile(caPath, ca, 0o600))

	_, err = transporthttp.NewClient(transporthttp.WithClientTLS(cfg), transporthttp.WithClientFS(fs))
	require.NoError(t, err, "the supplied filesystem works before registration")

	transporthttp.Register(test.FS)
	_, err = transporthttp.NewClient(transporthttp.WithClientTLS(cfg), transporthttp.WithClientFS(fs))
	require.NoError(t, err, "the supplied filesystem takes precedence over the registered filesystem")
}

func TestNewClientUsesBreakerThreshold(t *testing.T) {
	const endpoint = "https://example.com"
	base := &test.StatusSequenceRoundTripper{Codes: []int{http.StatusServiceUnavailable, http.StatusOK}}
	conn, err := transporthttp.NewClient(
		transporthttp.WithClientBreaker(breaker.NewConfig(test.NewBreaker(1))),
		transporthttp.WithClientRoundTripper(base),
	)
	require.NoError(t, err)

	res, err := conn.Get(endpoint)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Equal(t, http.StatusServiceUnavailable, res.StatusCode)

	res, err = conn.Get(endpoint)
	require.ErrorIs(t, err, breaker.ErrOpenState)
	require.Nil(t, res)
	require.Equal(t, 1, base.Calls, "the open breaker rejects the second request locally")
}

func TestNewClientWithLifecycle(t *testing.T) {
	for _, tt := range []struct {
		name       string
		closesIdle bool
	}{
		{name: "with idle cleanup", closesIdle: true},
		{name: "without idle cleanup"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lc := signaltest.NewLifecycle(t)
			t.Cleanup(lc.RequireStop)
			base := test.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}}, nil
			})
			pool := &idleClosingTransport{RoundTripperFunc: base}
			var rt http.RoundTripper = base
			if tt.closesIdle {
				rt = pool
			}

			conn, err := transporthttp.NewClient(
				transporthttp.WithClientRoundTripper(rt),
				transporthttp.WithClientLifecycle(lc),
			)
			require.NoError(t, err)
			lc.RequireStart()

			res, err := conn.Get("http://localhost")
			require.NoError(t, err)
			require.NoError(t, res.Body.Close())
			require.Equal(t, http.StatusOK, res.StatusCode)
			require.False(t, pool.closed, "the pool stays open while the application is running")

			lc.RequireStop()
			require.Equal(t, tt.closesIdle, pool.closed, "shutdown closes the pool when the transport supports idle cleanup")
		})
	}
}

func TestNewClientValidatesTLSConfig(t *testing.T) {
	transporthttp.Register(test.FS)

	_, err := transporthttp.NewClient(transporthttp.WithClientTLS(&tls.Config{Cert: "bob", Key: "bob"}))
	require.Error(t, err)

	_, err = transporthttp.NewClient(transporthttp.WithClientTLS(&tls.Config{}))
	require.NoError(t, err)

	_, err = transporthttp.NewClient(transporthttp.WithClientTLS(&tls.Config{CA: test.FilePath("certs/rootCA.pem")}), transporthttp.WithClientFS(nil))
	require.NoError(t, err)
}

func TestClientRoundTripperBypassesTLSConfig(t *testing.T) {
	called := false
	client, err := transporthttp.NewClient(
		transporthttp.WithClientRoundTripper(test.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
			called = true
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}}, nil
		})),
		transporthttp.WithClientTLS(&tls.Config{CA: "file:client-ca.pem"}),
		transporthttp.WithClientFS(test.ErrFS),
	)
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)

	res, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.True(t, called)
}

func TestClientNegativeTimeoutUsesDefault(t *testing.T) {
	client, err := transporthttp.NewClient(transporthttp.WithClientTimeout(-time.Second))
	require.NoError(t, err)
	require.Equal(t, time.DefaultTimeout.Duration(), client.Timeout)
}

func TestClientWithTokenDoesNotFollowCrossOriginRedirect(t *testing.T) {
	token := transporthttp.WithClientTokenGenerator(env.UserID("service-user"), test.NewGenerator("secret", nil))
	client, err := transporthttp.NewClient(token)
	require.NoError(t, err)

	prev, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/start", http.NoBody)
	require.NoError(t, err)

	next, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://other.example.com/target", http.NoBody)
	require.NoError(t, err)

	require.ErrorIs(t, client.CheckRedirect(next, []*http.Request{prev}), http.ErrUseLastResponse)

	client, err = transporthttp.NewClient(token, transporthttp.WithClientRedirect(nil))
	require.NoError(t, err)
	require.ErrorIs(t, client.CheckRedirect(next, []*http.Request{prev}), http.ErrUseLastResponse)
	require.NoError(t, client.CheckRedirect(prev, []*http.Request{prev}))

	client, err = transporthttp.NewClient(token, transporthttp.WithClientRedirect(func(*http.Request, []*http.Request) error {
		return test.ErrFailed
	}))
	require.NoError(t, err)
	require.ErrorIs(t, client.CheckRedirect(next, []*http.Request{prev}), http.ErrUseLastResponse)
	require.ErrorIs(t, client.CheckRedirect(prev, []*http.Request{prev}), test.ErrFailed)
}

func TestRoundTripperWithTokenDoesNotSendAuthorizationToCrossOriginRedirect(t *testing.T) {
	var attackerAuthorization string
	attacker := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		attackerAuthorization = req.Header.Get(http.AuthorizationKey)
	}))
	t.Cleanup(attacker.Close)

	var trustedAuthorization string
	trusted := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		trustedAuthorization = req.Header.Get(http.AuthorizationKey)
		res.Header().Set(http.LocationKey, attacker.URL+"/target")
		res.WriteHeader(http.StatusTemporaryRedirect)
	}))
	t.Cleanup(trusted.Close)

	rt, err := transporthttp.NewRoundTripper(
		transporthttp.WithClientTokenGenerator(env.UserID("service-user"), test.NewGenerator("secret", nil)),
	)
	require.NoError(t, err)

	client := &http.Client{Transport: rt}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, trusted.URL+"/start", http.NoBody)
	require.NoError(t, err)

	res, err := client.Do(req)
	require.ErrorIs(t, err, http.ErrUseLastResponse)
	require.Nil(t, res)
	require.Equal(t, "Bearer secret", trustedAuthorization)
	require.Empty(t, attackerAuthorization)
}

func TestRoundTripperRetriesThroughClientLimiter(t *testing.T) {
	clientLimiter, err := httplimiter.NewClientLimiter(
		test.NoopLifecycle{},
		limiter.NewKeyMap(),
		test.NewLimiterConfig("user-agent", "1m", 1),
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, clientLimiter.Close(t.Context())) })

	base := &test.StatusSequenceRoundTripper{Codes: []int{http.StatusServiceUnavailable, http.StatusOK}}
	log, capture := test.NewCaptureLogger()
	rt, err := transporthttp.NewRoundTripper(
		transporthttp.WithClientLogger(log),
		transporthttp.WithClientRoundTripper(base),
		transporthttp.WithClientLimiter(clientLimiter),
		transporthttp.WithClientRetry(httpretry.NewConfig(test.FastRetryConfig)),
		transporthttp.WithClientUserAgent(test.UserAgent),
	)
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com/hello", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.Nil(t, res)
	require.Error(t, err)
	require.True(t, status.IsLocalError(err))
	require.Equal(t, http.StatusTooManyRequests, status.Code(err))
	require.Equal(t, 1, base.Calls)

	record := capture.RequireSingleRecord(t)
	require.Equal(t, int64(2), record.Group("retry")["attempts"].Int64())
	require.Equal(t, int64(1), record.Group("retry")["count"].Int64())
	require.Equal(t, int64(1), record.Group("limiter")["rejected"].Int64())
	require.Equal(t, uint64(0), record.Group("limiter")["remaining"].Uint64())
}

func TestRoundTripperRetriesThroughClientBreaker(t *testing.T) {
	base := &test.StatusSequenceRoundTripper{Codes: []int{http.StatusServiceUnavailable, http.StatusOK}}
	log, capture := test.NewCaptureLogger()
	rt, err := transporthttp.NewRoundTripper(
		transporthttp.WithClientLogger(log),
		transporthttp.WithClientRoundTripper(base),
		transporthttp.WithClientRetry(httpretry.NewConfig(test.FastRetryConfig)),
		transporthttp.WithClientBreaker(breaker.NewConfig(
			test.NewBreaker(1),
			http.StatusServiceUnavailable,
		)),
	)
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com/hello", http.NoBody)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, breaker.ErrOpenState)
	require.True(t, status.IsLocalError(err))
	require.Equal(t, http.StatusServiceUnavailable, status.Code(err))
	require.Equal(t, 1, base.Calls)

	record := capture.RequireSingleRecord(t)
	require.Equal(t, int64(2), record.Group("retry")["attempts"].Int64())
	require.Equal(t, int64(1), record.Group("retry")["count"].Int64())
	require.Equal(t, int64(1), record.Group("breaker")["rejected"].Int64())
	require.Equal(t, int64(1), record.Group("breaker")["open"].Int64())
}

type idleClosingTransport struct {
	test.RoundTripperFunc
	closed bool
}

// CloseIdleConnections records shutdown of the pool.
func (r *idleClosingTransport) CloseIdleConnections() {
	r.closed = true
}
