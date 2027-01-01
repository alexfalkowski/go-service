package http_test

import (
	"cmp"
	"testing"

	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/stretchr/testify/require"
)

func TestGetCacheControl(t *testing.T) {
	header := http.Header{http.CacheControlKey: {"Private", "max-age=0,  no-store"}}
	value := http.GetCacheControl(header)
	require.Equal(t, "Private, max-age=0,  no-store", value.String())
	require.True(t, value.IsPrivate())
	require.True(t, value.IsNoStore())
	require.True(t, http.GetCacheControl(nil).IsEmpty())
}

func TestCacheControl(t *testing.T) {
	for _, tt := range []struct {
		name                                     string
		value                                    http.CacheControl
		empty, noStore, noCache, private, public bool
	}{
		{name: "empty", empty: true},
		{name: "combined", value: "Private,  NO-STORE", private: true, noStore: true},
		{name: "public", value: "public, max-age=300", public: true},
		{name: "unexpected arguments", value: "public=yes, no-store=false"},
		{name: "field names", value: `no-cache="foo, public, bar", private="baz"`, noCache: true, private: true},
		{name: "extension", value: `x-test="a\", no-store, b", x-private, no-cacheable`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.noStore, tt.value.IsNoStore())
			require.Equal(t, tt.noCache, tt.value.IsNoCache())
			require.Equal(t, tt.private, tt.value.IsPrivate())
			require.Equal(t, tt.public, tt.value.IsPublic())

			header := http.Header{http.CacheControlKey: {"original"}}
			tt.value.Set(header)
			require.Equal(t, tt.empty, tt.value.IsEmpty())
			require.Equal(t, cmp.Or(tt.value.String(), "original"), header.Get(http.CacheControlKey))
		})
	}
}
