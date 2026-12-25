package hooks_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/hooks"
	httphooks "github.com/alexfalkowski/go-service/v4/transport/http/hooks"
	webhooks "github.com/standard-webhooks/standard-webhooks/libraries/go"
	"github.com/stretchr/testify/require"
)

func TestWebhookVerifiesWhenNoHookIsConfigured(t *testing.T) {
	hook := httphooks.NewWebhook(nil, nil)
	req := &http.Request{Body: &test.ErrReaderCloser{}}

	require.NoError(t, hook.Verify(req))
}

func TestWebhookSignsWhenNoHookIsConfigured(t *testing.T) {
	hook := httphooks.NewWebhook(nil, nil)
	req := &http.Request{Body: &test.ErrReaderCloser{}}

	require.NoError(t, hook.Sign(req))
}

func TestSignOverwritesHeaders(t *testing.T) {
	hook := httphooks.NewWebhook(newHook(t), &test.IDSequenceGenerator{IDs: []string{"id-1", "id-2"}})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", http.NoBody)

	require.NoError(t, hook.Sign(req))
	require.NoError(t, hook.Sign(req))
	require.Equal(t, []string{"id-2"}, req.Header.Values(webhooks.HeaderWebhookID))
	require.Len(t, req.Header.Values(webhooks.HeaderWebhookSignature), 1)
	require.Len(t, req.Header.Values(webhooks.HeaderWebhookTimestamp), 1)
	require.NoError(t, hook.Verify(req))
}

func TestSignClosesOriginalBody(t *testing.T) {
	hook := httphooks.NewWebhook(newHook(t), &test.IDSequenceGenerator{IDs: []string{"id-1"}})
	body := &test.TrackedBody{Reader: strings.NewReader("body")}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", body)

	require.NoError(t, hook.Sign(req))
	require.True(t, body.Closed)
}

func TestVerifyClosesOriginalBody(t *testing.T) {
	hook := httphooks.NewWebhook(newHook(t), &test.IDSequenceGenerator{IDs: []string{"id-1"}})
	signReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", strings.NewReader("body"))
	require.NoError(t, hook.Sign(signReq))

	body := &test.TrackedBody{Reader: strings.NewReader("body")}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", body)
	req.Header = signReq.Header.Clone()

	require.NoError(t, hook.Verify(req))
	require.True(t, body.Closed)
}

func TestSignAndVerifyNilBody(t *testing.T) {
	hook := httphooks.NewWebhook(newHook(t), &test.IDSequenceGenerator{IDs: []string{"id-1"}})
	req := &http.Request{Header: make(http.Header)}

	require.NoError(t, hook.Sign(req))
	require.NotNil(t, req.Body)

	verifyReq := &http.Request{Header: req.Header.Clone()}
	require.NoError(t, hook.Verify(verifyReq))
	require.NotNil(t, verifyReq.Body)
}

func TestSignHandlesNilRequestHeader(t *testing.T) {
	hook := httphooks.NewWebhook(newHook(t), &test.IDSequenceGenerator{IDs: []string{"id-1"}})
	req := &http.Request{Body: http.NoBody}

	require.NoError(t, hook.Sign(req))
	require.NotEmpty(t, req.Header.Get(webhooks.HeaderWebhookID))
	require.NotEmpty(t, req.Header.Get(webhooks.HeaderWebhookSignature))
	require.NotEmpty(t, req.Header.Get(webhooks.HeaderWebhookTimestamp))
	require.NoError(t, hook.Verify(req))
}

func TestRoundTripperDelegatesRequestWhenNoHookIsConfigured(t *testing.T) {
	hook := httphooks.NewWebhook(nil, nil)
	rt := httphooks.NewRoundTripper(hook, test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: make(http.Header)}, nil
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", &test.ErrReaderCloser{})

	res, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
}

func TestRoundTripperDoesNotMutateRequest(t *testing.T) {
	hook := httphooks.NewWebhook(newHook(t), &test.IDSequenceGenerator{IDs: []string{"id-1"}})
	rt := httphooks.NewRoundTripper(hook, test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		require.NotEmpty(t, req.Header.Get(webhooks.HeaderWebhookID))
		require.NotEmpty(t, req.Header.Get(webhooks.HeaderWebhookSignature))
		require.NotEmpty(t, req.Header.Get(webhooks.HeaderWebhookTimestamp))

		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: make(http.Header)}, nil
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", http.NoBody)

	res, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Empty(t, req.Header.Values(webhooks.HeaderWebhookID))
	require.Empty(t, req.Header.Values(webhooks.HeaderWebhookSignature))
	require.Empty(t, req.Header.Values(webhooks.HeaderWebhookTimestamp))
}

func TestRoundTripperHandlesNilRequestHeader(t *testing.T) {
	hook := httphooks.NewWebhook(newHook(t), &test.IDSequenceGenerator{IDs: []string{"id-1"}})
	rt := httphooks.NewRoundTripper(hook, test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		require.NotEmpty(t, req.Header.Get(webhooks.HeaderWebhookID))
		require.NotEmpty(t, req.Header.Get(webhooks.HeaderWebhookSignature))
		require.NotEmpty(t, req.Header.Get(webhooks.HeaderWebhookTimestamp))

		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: make(http.Header)}, nil
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", http.NoBody)
	req.Header = nil

	res, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Nil(t, req.Header)
}

func TestRoundTripperDoesNotSignCrossOriginRedirect(t *testing.T) {
	hook := httphooks.NewWebhook(newHook(t), &test.IDSequenceGenerator{IDs: []string{"id-1"}})
	called := false
	rt := httphooks.NewRoundTripper(hook, test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: make(http.Header)}, nil
	}))

	prev := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://example.com/events", http.NoBody)
	body := &test.TrackedBody{Reader: strings.NewReader("body")}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://attacker.example.com/events", body)
	req.Response = &http.Response{Request: prev}

	res, err := rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, http.ErrUseLastResponse)
	require.False(t, called)
	require.Empty(t, req.Header.Values(webhooks.HeaderWebhookID))
	require.Empty(t, req.Header.Values(webhooks.HeaderWebhookSignature))
	require.Empty(t, req.Header.Values(webhooks.HeaderWebhookTimestamp))
	require.True(t, body.Closed)
}

func TestRoundTripperWithNilHookDelegatesCrossOriginRedirect(t *testing.T) {
	called := false
	rt := httphooks.NewRoundTripper(nil, test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: make(http.Header)}, nil
	}))

	prev := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://example.com/events", http.NoBody)
	body := &test.TrackedBody{Reader: strings.NewReader("body")}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://attacker.example.com/events", body)
	req.Response = &http.Response{Request: prev}

	res, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.True(t, called)
	require.False(t, body.Closed)
}

func TestRoundTripperClosesBodyOnSignError(t *testing.T) {
	hook := httphooks.NewWebhook(newHook(t), &test.IDSequenceGenerator{IDs: []string{"id-1"}})
	called := false
	rt := httphooks.NewRoundTripper(hook, test.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, nil
	}))
	body := &errTrackedBody{TrackedBody: &test.TrackedBody{Reader: strings.NewReader("body")}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", body)

	res, err := rt.RoundTrip(req)
	require.Nil(t, res)
	require.ErrorIs(t, err, test.ErrFailed)
	require.False(t, called)
	require.True(t, body.Closed)
}

func TestHandlerDelegatesRequestWhenNoHookIsConfigured(t *testing.T) {
	handler := httphooks.NewHandler(nil)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", http.NoBody)
	res := httptest.NewRecorder()
	called := false

	handler.ServeHTTP(res, req, func(http.ResponseWriter, *http.Request) {
		called = true
	})

	require.True(t, called)
	require.Equal(t, http.StatusOK, res.Code)
}

type errTrackedBody struct {
	*test.TrackedBody
}

func newHook(t *testing.T) *hooks.Hook {
	t.Helper()

	hook, err := hooks.NewHook(test.FS, test.NewHook())
	require.NoError(t, err)

	return hook
}

func (*errTrackedBody) Read([]byte) (int, error) {
	return 0, test.ErrFailed
}
