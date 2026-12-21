package http_test

import (
	"log/slog"
	"testing"

	"github.com/alexfalkowski/go-service/v3/config/server"
	"github.com/alexfalkowski/go-service/v3/context"
	tls "github.com/alexfalkowski/go-service/v3/crypto/tls/config"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/content/unary"
	"github.com/alexfalkowski/go-service/v3/net/http/media"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/runtime"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/time"
	transporthttp "github.com/alexfalkowski/go-service/v3/transport/http"
	"github.com/stretchr/testify/require"
)

func TestRejectsInvalidServer(t *testing.T) {
	transporthttp.Register(test.FS)

	cfg := &transporthttp.Config{
		TLS:     test.NewTLSConfig("certs/client-cert.pem", "secrets/none"),
		Timeout: 5 * time.Second,
	}
	params := transporthttp.ServerParams{
		Shutdowner: test.NewShutdowner(),
		Config:     cfg,
	}

	_, err := transporthttp.NewServer(params)
	require.Error(t, err)
}

func TestServerRejectsCAOnlyTLS(t *testing.T) {
	transporthttp.Register(test.FS)

	cfg := &transporthttp.Config{
		TLS:     &tls.Config{CA: test.FilePath("certs/rootCA.pem")},
		Timeout: 5 * time.Second,
	}
	params := transporthttp.ServerParams{
		Shutdowner: test.NewShutdowner(),
		Config:     cfg,
	}

	_, err := transporthttp.NewServer(params)
	require.ErrorIs(t, err, server.ErrMissingKeyPair)
}

func TestServerSkipsStartupWhenDisabled(t *testing.T) {
	srv, err := transporthttp.NewServer(transporthttp.ServerParams{Config: nil})

	require.NoError(t, err)
	require.Nil(t, srv)
}

func TestServerMaxReceiveSize(t *testing.T) {
	cfg := test.NewInsecureTransportConfig()
	cfg.HTTP.MaxReceiveSize = 64

	world := test.NewWorld(t, test.WithWorldTransportConfig(cfg), test.WithWorldHTTP())
	view := world.MVCServer.NewFullView("views/error.tmpl")
	require.True(t, world.MVCServer.Error(http.StatusRequestEntityTooLarge, func(ctx context.Context) (*mvc.View, *mvc.Error[any]) {
		req := meta.Request(ctx)
		if n, err := io.Copy(io.Discard, req.Body); err != nil || n != 0 || req.GetBody != nil {
			return nil, nil
		}
		return view, &mvc.Error[any]{Message: "Too large for " + req.URL.Path}
	}))
	require.True(t, world.MVCServer.Error(http.StatusUnsupportedMediaType, func(ctx context.Context) (*mvc.View, *mvc.Error[any]) {
		if n, err := io.Copy(io.Discard, meta.Request(ctx).Body); err != nil || n != 5 {
			return nil, nil
		}
		return view, &mvc.Error[any]{Message: "Unsupported upload"}
	}))
	world.HandleRoute("POST /hello", unary.NewRequestHandler(test.UnaryContent, func(_ context.Context, _ *test.Request) (*test.Response, error) {
		return &test.Response{Greeting: "hello"}, nil
	}))
	world.Start()

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)

	res, body, err := world.PostBody(
		t.Context(),
		world.PathServerURL("http", "hello"),
		header,
		strings.NewReader(`{"name":"`+strings.Repeat("a", 256)+`"}`),
	)
	require.NoError(t, err)
	require.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
	require.Equal(t, "http: request entity too large", body)

	header.Set(http.AcceptKey, media.HTML)
	for name, reader := range map[string]io.Reader{
		"declared": strings.NewReader(strings.Repeat("a", 256)),
		"unknown":  &test.UnknownLengthReader{Reader: strings.NewReader(strings.Repeat("a", 256))},
	} {
		t.Run(name, func(t *testing.T) {
			res, body, err := world.PostBody(t.Context(), world.PathServerURL("http", "hello"), header, reader)
			require.NoError(t, err)
			require.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
			require.Contains(t, body, "Too large for /hello")
		})
	}

	header.Set(http.ContentTypeKey, "application/unknown")
	res, body, err = world.PostBody(t.Context(), world.PathServerURL("http", "hello"), header, strings.NewReader("hello"))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnsupportedMediaType, res.StatusCode)
	require.Contains(t, body, "Unsupported upload")
}

func TestServerCancelsUnaryRequestContextAtConfiguredTimeout(t *testing.T) {
	cfg := test.NewInsecureTransportConfig()
	cfg.HTTP.Timeout = 10 * time.Millisecond

	world := test.NewWorld(t, test.WithWorldTransportConfig(cfg), test.WithWorldHTTP())
	errch := make(chan error, 1)
	world.HandleRoute("GET /timeout", http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		select {
		case <-req.Context().Done():
			errch <- req.Context().Err()
		case <-time.After(50 * time.Millisecond):
			errch <- nil
		}
	}))
	world.Start()

	_, _ = world.GetNoBody(t.Context(), world.PathServerURL("http", "timeout"), http.Header{})

	require.ErrorIs(t, <-errch, context.DeadlineExceeded)
}

func TestServerDoesNotCancelStreamingRequestContextAtConfiguredTimeout(t *testing.T) {
	cfg := test.NewInsecureTransportConfig()
	cfg.HTTP.Timeout = 10 * time.Millisecond

	world := test.NewWorld(t, test.WithWorldTransportConfig(cfg), test.WithWorldHTTP())
	errch := make(chan error, 1)
	world.HandleRoute("GET /stream", http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		select {
		case <-req.Context().Done():
			errch <- req.Context().Err()
		case <-time.After(50 * time.Millisecond):
			errch <- nil
		}
	}), http.WithRouteStreaming())
	world.Start()

	_, _ = world.GetNoBody(t.Context(), world.PathServerURL("http", "stream"), http.Header{})

	require.NoError(t, <-errch)
}

func TestServerMaxReceiveSizeWithUnknownLength(t *testing.T) {
	cfg := test.NewInsecureTransportConfig()
	cfg.HTTP.MaxReceiveSize = 64

	world := test.NewWorld(t, test.WithWorldTransportConfig(cfg), test.WithWorldHTTP())
	world.HandleRoute("POST /hello", unary.NewRequestHandler(test.UnaryContent, func(_ context.Context, _ *test.Request) (*test.Response, error) {
		return &test.Response{Greeting: "hello"}, nil
	}))
	world.Start()

	header := http.Header{}
	header.Set(http.ContentTypeKey, media.JSON)

	res, body, err := world.PostBody(
		t.Context(),
		world.PathServerURL("http", "hello"),
		header,
		&test.UnknownLengthReader{Reader: strings.NewReader(`{"name":"` + strings.Repeat("a", 256) + `"}`)},
	)
	require.NoError(t, err)
	require.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
	require.Equal(t, "http: request entity too large", body)
}

func TestRouteMissKeepsUnaryLimits(t *testing.T) {
	cfg := test.NewInsecureTransportConfig()
	cfg.HTTP.MaxReceiveSize = 64
	world := test.NewWorld(t, test.WithWorldHTTP(), test.WithWorldTransportConfig(cfg),
		test.WithWorldToken(nil, test.NewVerifier("test")))
	world.HandleRoute("POST /service/watch", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusNoContent)
	}), http.WithRouteStreaming())
	view := world.MVCServer.NewFullView("views/error.tmpl")
	world.MVCServer.Error(http.StatusNotFound, func(ctx context.Context) (*mvc.View, *mvc.Error[any]) {
		if _, ok := ctx.Deadline(); !ok {
			return nil, nil
		}
		return view, &mvc.Error[any]{Message: "Missing page"}
	})
	world.Start()

	url := world.PathServerURL("http", "service%2Fwatch")
	header := http.Header{http.AcceptKey: {media.HTML}}
	res, body, err := world.PostBody(t.Context(), url, header, http.NoBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, res.StatusCode)
	require.Contains(t, body, "Missing page")

	reader := &test.UnknownLengthReader{Reader: strings.NewReader(strings.Repeat("a", 65))}
	res, _, err = world.PostBody(t.Context(), url, header, reader)
	require.NoError(t, err)
	require.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
}

func TestServerRecoversPanic(t *testing.T) {
	log, capture := newPanicTestLogger(t)
	world := test.NewWorld(t, test.WithWorldHTTP(), test.WithWorldLogger(log))
	world.HandleRoute("GET /panic", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("test panic")
	}))
	world.HandleRoute("GET /panic-after-informational", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusEarlyHints)
		panic("test panic after informational response")
	}))
	world.HandleRoute("GET /panic-after-write", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusOK)
		_, _ = res.Write([]byte("partial"))
		res.(interface{ Flush() }).Flush()
		res.WriteHeader(http.StatusEarlyHints)
		panic("test panic after commit")
	}))
	world.HandleRoute("GET /panic-operation", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("test operation panic")
	}), http.WithRouteOperation())
	world.HandleRoute("GET /panic-after-error", http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		_ = status.WriteError(req.Context(), res, status.BadRequestError(test.ErrInvalid))
		res.(interface{ Flush() }).Flush()
		panic("test panic after error")
	}))
	world.HandleHello()
	world.Start()

	res, body, err := world.GetBody(t.Context(), world.PathServerURL("http", "panic"), http.Header{})
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, res.StatusCode)
	require.Equal(t, "http: internal server error", body)
	requirePanicLog(t, capture, "test panic", "/panic")

	res, body, err = world.GetBody(t.Context(), world.PathServerURL("http", "panic-after-informational"), http.Header{})
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, res.StatusCode)
	require.Equal(t, "http: internal server error", body)
	requirePanicLog(t, capture, "test panic after informational response", "/panic-after-informational")

	_, _, err = world.GetBody(t.Context(), world.PathServerURL("http", "panic-after-write"), http.Header{http.AcceptEncodingKey: {"identity"}})
	require.Error(t, err)
	requirePanicLog(t, capture, "test panic after commit", "/panic-after-write")

	res, body, err = world.GetBody(t.Context(), world.PathServerURL("http", "panic-operation"), http.Header{})
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, res.StatusCode)
	require.Equal(t, "http: internal server error", body)

	_, _, err = world.GetBody(t.Context(), world.PathServerURL("http", "panic-after-error"), http.Header{http.AcceptEncodingKey: {"identity"}})
	require.Error(t, err)
	requirePanicLog(t, capture, "test panic after error", "/panic-after-error")

	res, body, err = world.GetBody(t.Context(), world.PathServerURL("http", "hello"), http.Header{})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "hello!", body)
}

func newPanicTestLogger(t *testing.T) (*logger.Logger, *test.CaptureHandler) {
	t.Helper()

	original := slog.Default()
	t.Cleanup(func() { slog.SetDefault(original) })
	log, err := logger.NewLogger(logger.LoggerParams{
		Config: &logger.Config{Kind: "json"},
		Limit:  1024,
	})
	require.NoError(t, err)
	capture := &test.CaptureHandler{}
	log.Logger = slog.New(capture)
	return log, capture
}

func requirePanicLog(t *testing.T, capture *test.CaptureHandler, panicMessage, route string) {
	t.Helper()

	for _, record := range capture.Snapshot() {
		if record.Message != "http: panic" || record.Attrs["http.route"].String() != route {
			continue
		}

		err, ok := record.Attrs["error"].Any().(error)
		if !ok || !errors.Is(err, runtime.ErrRecovered) || !strings.Contains(err.Error(), panicMessage) {
			continue
		}

		require.Equal(t, slog.LevelError, record.Level)
		require.Equal(t, "http", record.Attrs["system"].String())
		require.Equal(t, "get", record.Attrs["http.request.method"].String())
		require.NotEmpty(t, record.Attrs["request_id"].String())

		return
	}

	require.Failf(t, "panic log not found", "route: %q, panic message: %q", route, panicMessage)
}
