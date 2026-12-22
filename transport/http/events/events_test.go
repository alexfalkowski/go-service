package events_test

import (
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/hooks"
	"github.com/alexfalkowski/go-service/v3/id/uuid"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/events"
	"github.com/alexfalkowski/go-service/v3/runtime"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/time"
	transporthttp "github.com/alexfalkowski/go-service/v3/transport/http"
	transportevents "github.com/alexfalkowski/go-service/v3/transport/http/events"
	eventhooks "github.com/alexfalkowski/go-service/v3/transport/http/events/hooks"
	httphooks "github.com/alexfalkowski/go-service/v3/transport/http/hooks"
	webhooks "github.com/standard-webhooks/standard-webhooks/libraries/go"
	"github.com/stretchr/testify/require"
)

func TestSendReceiveWithRoundTripper(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldRoundTripper(http.DefaultTransport), test.WithWorldHTTP())

	world.RegisterEvents(t.Context())

	ctx := world.EventsContext(t.Context())

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := world.Sender.Send(ctx, e)
	test.RequireACK(t, result)
	require.NotNil(t, world.Event)
	require.Equal(t, "test", bytes.String(e.Data()))
}

func TestSendReceiveWithoutRoundTripper(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())

	world.RegisterEvents(t.Context())

	ctx := world.EventsContext(t.Context())

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := world.Sender.Send(ctx, e)
	test.RequireACK(t, result)
	require.NotNil(t, world.Event)
	require.Equal(t, "test", bytes.String(e.Data()))
}

func TestSendNotReceive(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldRoundTripper(&test.HeaderDeletingRoundTripper{
			RoundTripper: http.DefaultTransport,
			Header:       webhooks.HeaderWebhookID,
		}),
		test.WithWorldHTTP(),
	)

	world.RegisterEvents(t.Context())

	ctx := world.EventsContext(t.Context())

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := world.Sender.Send(ctx, e)
	test.RequireNACK(t, result)
	require.Nil(t, world.Event)
}

func TestReceiveRequiresWebhook(t *testing.T) {
	mux := http.NewServeMux()
	router := http.NewRouter(mux, http.NewRoutePolicy())
	receiver := transportevents.NewReceiver(router, nil)

	err := receiver.Register(t.Context(), "/events", func(context.Context, events.Event) events.Result {
		return nil
	})
	require.ErrorIs(t, err, eventhooks.ErrMissingWebhook)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/events", http.NoBody)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestReceiveRejectsUnsignedEvent(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldHTTP())
	world.RegisterEvents(t.Context())
	sender := transportevents.NewSender(world.HTTPClient, nil)

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := sender.Send(world.EventsContext(t.Context()), e)
	test.RequireNACK(t, result)
	require.ErrorIs(t, result, events.NewHTTPResult(http.StatusBadRequest, ""))
	require.Nil(t, world.Event)
}

func TestReceiveAcceptsPreviousWebhookSecret(t *testing.T) {
	mux := http.NewServeMux()
	router := http.NewRouter(mux, http.NewRoutePolicy())
	receiver := transportevents.NewReceiver(router, httphooks.NewWebhook(newRotatingHook(t), nil))
	var received *events.Event
	require.NoError(t, receiver.Register(t.Context(), "/events", func(_ context.Context, e events.Event) events.Result {
		received = &e
		return nil
	}))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	sender := transportevents.NewSender(server.Client(),
		httphooks.NewWebhook(newSingleHook(t, webhookSecret("b3RoZXI=")), &test.IDSequenceGenerator{IDs: []string{"id-1"}}),
	)

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := sender.Send(events.ContextWithTarget(t.Context(), server.URL+"/events"), e)
	test.RequireACK(t, result)
	require.NotNil(t, received)
	require.Equal(t, "test", bytes.String(received.Data()))
}

func TestSenderReusesWebhookIDAcrossRetries(t *testing.T) {
	receiver := httphooks.NewWebhook(newSingleHook(t, webhookSecret("dGVzdA==")), nil)
	ids := make(chan string, 2)
	verificationErrors := make(chan error, 2)
	attempt := 0
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		verificationErrors <- receiver.Verify(req)
		ids <- req.Header.Get(webhooks.HeaderWebhookID)

		if attempt == 0 {
			attempt++
			res.WriteHeader(http.StatusServiceUnavailable)
			return
		}

		res.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	sender := transportevents.NewSender(server.Client(),
		httphooks.NewWebhook(newSingleHook(t, webhookSecret("dGVzdA==")), &test.IDSequenceGenerator{IDs: []string{"id-1", "id-2"}}),
	)
	e := events.NewEvent()
	e.SetID("event-1")
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	ctx := events.ContextWithTarget(t.Context(), server.URL+"/events")
	ctx = events.ContextWithRetriesConstantBackoff(ctx, time.Nanosecond.Duration(), 1)
	result := sender.Send(ctx, e)

	test.RequireACK(t, result)
	require.NoError(t, <-verificationErrors)
	require.NoError(t, <-verificationErrors)
	require.Equal(t, "id-1", <-ids)
	require.Equal(t, "id-1", <-ids)
}

func TestReceiveCanReportProcessingFailure(t *testing.T) {
	world := test.NewStartedWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldHTTP())
	require.NoError(t, world.Receiver.Register(t.Context(), "/events", func(_ context.Context, _ events.Event) events.Result {
		return events.NewHTTPResult(http.StatusServiceUnavailable, "processor unavailable")
	}))

	ctx := world.EventsContext(t.Context())

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := world.Sender.Send(ctx, e)
	test.RequireNACK(t, result)
	require.Nil(t, world.Event)
}

func TestReceiveLogsPanickingProcessor(t *testing.T) {
	capture := &test.CaptureHandler{}
	original := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(original)
	})
	log, err := logger.NewLogger(logger.LoggerParams{
		Config: &logger.Config{Kind: "json"},
		Limit:  1024,
	})
	require.NoError(t, err)
	log.Logger = slog.New(capture)
	world := test.NewWorld(t,
		test.WithWorldHTTP(),
		test.WithWorldLogger(log),
	)
	require.NoError(t, world.Receiver.Register(t.Context(), "/events", func(context.Context, events.Event) events.Result {
		panic("processor exploded")
	}))
	world.Start()

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := world.Sender.Send(world.EventsContext(t.Context()), e)
	test.RequireNACK(t, result)
	require.Contains(t, result.Error(), "500")
	require.NotContains(t, result.Error(), "processor exploded")

	panicLogs := 0
	for _, record := range capture.Snapshot() {
		if record.Message != "http: panic" {
			continue
		}

		panicLogs++
		err, ok := record.Attrs["error"].Any().(error)
		require.True(t, ok)
		require.ErrorIs(t, err, runtime.ErrRecovered)
		require.Contains(t, err.Error(), "processor exploded")
		require.Equal(t, slog.LevelError, record.Level)
		require.Equal(t, "http", record.Attrs["system"].String())
		require.Equal(t, "/events", record.Attrs["http.route"].String())
		require.Equal(t, "post", record.Attrs["http.request.method"].String())
		require.Equal(t, int64(http.StatusInternalServerError), record.Attrs["code"].Int64())
		require.NotEmpty(t, record.Attrs["duration"].String())
		require.NotEmpty(t, record.Attrs["request_id"].String())
	}

	require.Equal(t, 1, panicLogs)
}

func TestReceiveBypassesTransportTokenAuth(t *testing.T) {
	world := test.NewStartedWorld(t,
		test.WithWorldTelemetry("otlp"),
		test.WithWorldHTTP(),
		test.WithWorldToken(nil, test.NewVerifier("transport-token")),
	)
	world.RegisterEvents(t.Context())

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := world.Sender.Send(world.EventsContext(t.Context()), e)

	test.RequireACK(t, result)
	require.NotNil(t, world.Event)
	event := world.Event
	require.Equal(t, "test", bytes.String(event.Data()))
}

func TestSenderWithWebhookDoesNotFollowCrossOriginRedirect(t *testing.T) {
	var attackerSignature string
	attacker := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		attackerSignature = req.Header.Get(webhooks.HeaderWebhookSignature)
	}))
	t.Cleanup(attacker.Close)

	var trustedSignature string
	trusted := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			res.Header().Set(webhooks.HeaderWebhookSignature, req.Header.Get(webhooks.HeaderWebhookSignature))
			res.WriteHeader(http.StatusNoContent)
			return
		}
		trustedSignature = req.Header.Get(webhooks.HeaderWebhookSignature)
		res.Header().Set(http.LocationKey, attacker.URL+"/events")
		res.WriteHeader(http.StatusTemporaryRedirect)
	}))
	t.Cleanup(trusted.Close)

	hook, err := hooks.NewHook(test.FS, test.NewHook())
	require.NoError(t, err)

	client := trusted.Client()
	sender := transportevents.NewSender(client, httphooks.NewWebhook(hook, uuid.NewGenerator()))

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := sender.Send(events.ContextWithTarget(t.Context(), trusted.URL+"/events"), e)
	test.RequireNACK(t, result)
	require.NotEmpty(t, trustedSignature)
	require.Empty(t, attackerSignature)

	res, err := client.Get(trusted.URL)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Empty(t, res.Header.Get(webhooks.HeaderWebhookSignature), "ordinary requests stay unsigned")
}

func TestSenderUsesStructuredEncoding(t *testing.T) {
	contentTypes := make(chan string, 1)
	specVersions := make(chan string, 1)
	bodies := make(chan string, 1)
	readErrors := make(chan error, 1)

	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		data, _, err := io.ReadAll(req.Body)
		contentTypes <- req.Header.Get(http.ContentTypeKey)
		specVersions <- req.Header.Get(events.SpecVersionKey)
		bodies <- bytes.String(data)
		readErrors <- err

		res.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	sender := transportevents.NewSender(server.Client(), nil)

	e := events.NewEvent()
	e.SetID("event-1")
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := sender.Send(events.ContextWithTarget(t.Context(), server.URL+"/events"), e)
	require.NoError(t, <-readErrors)
	test.RequireACK(t, result)
	require.Equal(t, "application/cloudevents+json", <-contentTypes)
	require.Empty(t, <-specVersions)
	body := <-bodies
	require.Contains(t, body, `"id":"event-1"`)
	require.Contains(t, body, `"type":"example.type"`)
}

func TestSenderUsesBinaryEncoding(t *testing.T) {
	contentTypes := make(chan string, 1)
	specVersions := make(chan string, 1)
	ids := make(chan string, 1)
	sources := make(chan string, 1)
	types := make(chan string, 1)
	bodies := make(chan string, 1)
	readErrors := make(chan error, 1)

	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		data, _, err := io.ReadAll(req.Body)
		contentTypes <- req.Header.Get(http.ContentTypeKey)
		specVersions <- req.Header.Get(events.SpecVersionKey)
		ids <- req.Header.Get(events.IDKey)
		sources <- req.Header.Get(events.SourceKey)
		types <- req.Header.Get(events.TypeKey)
		bodies <- bytes.String(data)
		readErrors <- err

		res.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	sender := transportevents.NewSender(server.Client(), nil, transportevents.WithSenderEncoding(transportevents.SenderEncodingBinary))

	e := events.NewEvent()
	e.SetID("event-1")
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	result := sender.Send(events.ContextWithTarget(t.Context(), server.URL+"/events"), e)
	require.NoError(t, <-readErrors)
	test.RequireACK(t, result)
	require.Equal(t, events.TextPlain, <-contentTypes)
	require.Equal(t, "1.0", <-specVersions)
	require.Equal(t, "event-1", <-ids)
	require.Equal(t, "example/uri", <-sources)
	require.Equal(t, "example.type", <-types)
	require.Equal(t, "test", <-bodies)
}

func TestSenderUsesDefaultTimeout(t *testing.T) {
	start, deadline := sendWithDeadline(t)
	remaining := time.Duration(deadline.Sub(start))

	require.LessOrEqual(t, remaining, time.DefaultTimeout+time.Second)
	require.Greater(t, remaining, 29*time.Second)
}

func TestSenderUsesConfiguredTimeout(t *testing.T) {
	start, deadline := sendWithDeadline(t, transporthttp.WithClientTimeout(time.Second))
	remaining := time.Duration(deadline.Sub(start))

	require.LessOrEqual(t, remaining, time.Second+100*time.Millisecond)
	require.Greater(t, remaining, 900*time.Millisecond)
}

func TestReceiveUsesServerMaxReceiveSizeBeforeWebhookVerification(t *testing.T) {
	cfg := test.NewInsecureTransportConfig()
	cfg.HTTP.MaxReceiveSize = 64

	world := test.NewWorld(t, test.WithWorldTelemetry("otlp"), test.WithWorldTransportConfig(cfg), test.WithWorldHTTP())
	world.RegisterEvents(t.Context())
	world.Start()

	body := strings.Repeat("a", 256)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, world.PathServerURL("http", "events"), strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set(http.ContentTypeKey, "application/cloudevents+json")

	hook, err := hooks.NewHook(test.FS, test.NewHook())
	require.NoError(t, err)
	require.NoError(t, httphooks.NewWebhook(hook, uuid.NewGenerator()).Sign(req))

	res, err := world.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, res.Body.Close()) })

	require.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
	require.Nil(t, world.Event)
}

func sendWithDeadline(t *testing.T, opts ...transporthttp.ClientOption) (time.Time, time.Time) {
	t.Helper()

	deadlines := make(chan time.Time, 1)
	rt := test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		deadline, ok := req.Context().Deadline()
		require.True(t, ok)
		deadlines <- deadline

		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody, Header: http.Header{}}, nil
	})
	opts = append(opts, transporthttp.WithClientRoundTripper(rt))
	client, err := transporthttp.NewClient(opts...)
	require.NoError(t, err)
	sender := transportevents.NewSender(client, nil)

	e := events.NewEvent()
	e.SetSource("example/uri")
	e.SetType("example.type")
	require.NoError(t, e.SetData(events.TextPlain, "test"))

	start := time.Now()
	result := sender.Send(events.ContextWithTarget(t.Context(), "http://example.com/events"), e)
	test.RequireACK(t, result)

	return start, <-deadlines
}

func newRotatingHook(t *testing.T) *hooks.Hook {
	t.Helper()

	hook, err := hooks.NewHook(test.FS, &hooks.Config{
		Key: "current",
		Secrets: hooks.Secrets{
			"current":  webhookSecret("dGVzdA=="),
			"previous": webhookSecret("b3RoZXI="),
		},
	})
	require.NoError(t, err)

	return hook
}

func newSingleHook(t *testing.T, secret string) *hooks.Hook {
	t.Helper()

	hook, err := hooks.NewHook(test.FS, newHookConfig(secret))
	require.NoError(t, err)

	return hook
}

func newHookConfig(secret string) *hooks.Config {
	return &hooks.Config{
		Key: "current",
		Secrets: hooks.Secrets{
			"current": secret,
		},
	}
}

func webhookSecret(secret string) string {
	return "whsec_" + secret
}
