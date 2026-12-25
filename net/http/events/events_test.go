package events_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/net/http/events"
	"github.com/stretchr/testify/require"
)

func TestIsJSON(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		contentType string
		want        bool
	}{
		{name: "omitted", want: true},
		{name: "JSON", contentType: "application/json", want: true},
		{name: "JSON with parameters", contentType: "application/json; charset=utf-8", want: true},
		{name: "plain text", contentType: "text/plain"},
		{name: "JSON suffix", contentType: "application/problem+json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			event := events.NewEvent()
			event.SetDataContentType(tc.contentType)
			require.Equal(t, tc.want, events.IsJSON(event))
		})
	}
}
