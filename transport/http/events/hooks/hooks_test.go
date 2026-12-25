package hooks_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/events"
	"github.com/alexfalkowski/go-service/v4/transport/hooks"
	eventhooks "github.com/alexfalkowski/go-service/v4/transport/http/events/hooks"
	httphooks "github.com/alexfalkowski/go-service/v4/transport/http/hooks"
	"github.com/stretchr/testify/require"
)

func TestHandlerRequiresWebhook(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		handler, err := eventhooks.NewHandler(nil, http.NewServeMux())
		require.ErrorIs(t, err, eventhooks.ErrMissingWebhook)
		require.Nil(t, handler)
	})

	t.Run("unconfigured", func(t *testing.T) {
		handler, err := eventhooks.NewHandler(&eventhooks.Webhook{}, http.NewServeMux())
		require.ErrorIs(t, err, eventhooks.ErrMissingWebhook)
		require.Nil(t, handler)
	})
}

func TestHandlerRejectsBinaryCloudEventsWithWebhook(t *testing.T) {
	webhook, err := hooks.NewHook(test.FS, test.NewHook())
	require.NoError(t, err)

	called := false
	handler, err := eventhooks.NewHandler(
		httphooks.NewWebhook(webhook, nil),
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			called = true
		}),
	)
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", http.NoBody)
	req.Header.Set(events.SpecVersionKey, "1.0")
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req)

	require.False(t, called)
	require.Equal(t, http.StatusBadRequest, res.Code)
}
