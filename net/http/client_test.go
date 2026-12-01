package http_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/stretchr/testify/require"
)

func TestClientRecordsSpanWithRemoteParent(t *testing.T) {
	exporter := test.EnableIsolatedSpanExporter(t)
	client := http.NewClient(test.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	}), 0)
	parent := tracer.NewSpanContext(tracer.SpanContextConfig{
		TraceID:    tracer.TraceID{1},
		SpanID:     tracer.SpanID{2},
		TraceFlags: tracer.FlagsSampled,
		Remote:     true,
	})
	ctx := tracer.ContextWithRemoteSpanContext(t.Context(), parent)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com", http.NoBody)
	require.NoError(t, err)
	res, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	spans := exporter.Spans()
	require.Len(t, spans, 1)
	require.Equal(t, tracer.SpanKindClient, spans[0].SpanKind())
	require.Equal(t, parent, spans[0].Parent())
}

func TestClosingRoundTripperClosesBodyWhenRequested(t *testing.T) {
	t.Parallel()

	rt := http.ClosingRoundTripper(func(*http.Request) (*http.Response, error, bool) {
		return nil, io.ErrUnexpectedEOF, true
	})
	body := &test.TrackedBody{Reader: strings.NewReader("body")}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", body)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.True(t, body.Closed)
}

func TestClosingRoundTripperLeavesDelegatedBodyOpen(t *testing.T) {
	t.Parallel()

	rt := http.ClosingRoundTripper(func(*http.Request) (*http.Response, error, bool) {
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}}, nil, false
	})
	body := &test.TrackedBody{Reader: strings.NewReader("body")}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", body)
	require.NoError(t, err)

	res, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.False(t, body.Closed)
}
