package content_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/encoding"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/content"
	"github.com/alexfalkowski/go-service/v4/net/http/content/unary"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/rest"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	transporthttp "github.com/alexfalkowski/go-service/v4/transport/http"
	"github.com/stretchr/testify/require"
)

func TestUnaryAllowsResponseAtMaxResponseSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.Text)
		_, _ = io.WriteString(res, "hello")
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(server.Client(), test.ClientContent.WithMaxResponseSize(5))

	err := c.Get(t.Context(), server.URL, content.Options{})
	require.NoError(t, err)
}

func TestUnaryAllowsEmptyResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.JSON)
		res.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(server.Client(), test.ClientContent)
	response := test.Response{Greeting: "unchanged"}

	err := c.Get(t.Context(), server.URL, content.Options{Response: &response})

	require.NoError(t, err)
	require.Equal(t, "unchanged", response.Greeting)
}

func TestUnaryUsesConfiguredTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.Text)
		res.WriteHeader(http.StatusOK)
		res.(http.Flusher).Flush()
		<-req.Context().Done()
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(&http.Client{Timeout: (10 * time.Millisecond).Duration()}, test.ClientContent)

	err := c.Get(t.Context(), server.URL, content.Options{})

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestUnaryRejectsResponseOverMaxResponseSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.Text)
		_, _ = io.WriteString(res, "hello!")
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(server.Client(), test.ClientContent.WithMaxResponseSize(5))

	err := c.Get(t.Context(), server.URL, content.Options{})
	require.Error(t, err)
	require.EqualError(t, err, "http: request entity too large")
	require.Equal(t, http.StatusRequestEntityTooLarge, status.Code(err))

	shared := rest.NewClient(server.Client(), test.ClientContent)
	require.NoError(t, shared.Get(t.Context(), server.URL, rest.Options{}))
}

func TestUnaryRejectsErrorResponseOverMaxResponseSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.Error)
		res.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(res, "too large")
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(server.Client(), test.ClientContent.WithMaxResponseSize(5))

	err := c.Get(t.Context(), server.URL, content.Options{})
	require.Error(t, err)
	require.EqualError(t, err, "http: request entity too large")
	require.Equal(t, http.StatusRequestEntityTooLarge, status.Code(err))
}

func TestUnaryPreservesErrorMediaStatusCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.Error)
		res.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(res, "bad request")
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(server.Client(), test.ClientContent)

	err := c.Get(t.Context(), server.URL, content.Options{})
	require.Error(t, err)
	require.EqualError(t, err, "bad request")
	require.Equal(t, http.StatusBadRequest, status.Code(err))
}

func TestUnaryUsesDefaultMessageForNonstandardErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.Text)
		res.WriteHeader(http.StatusClientClosedRequest)
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(server.Client(), test.ClientContent)

	err := c.Get(t.Context(), server.URL, content.Options{})
	require.Error(t, err)
	require.EqualError(t, err, "http: client closed request")
	require.Equal(t, http.StatusClientClosedRequest, status.Code(err))
}

func TestUnaryNormalizesErrorMediaSuccessStatusCode(t *testing.T) {
	tests := []struct {
		name string
		code int
	}{
		{name: "ok", code: http.StatusOK},
		{name: "redirect", code: 302},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
				res.Header().Set(http.ContentTypeKey, media.Error)
				res.WriteHeader(tt.code)
				_, _ = io.WriteString(res, "upstream error")
			}))
			t.Cleanup(server.Close)

			c := rest.NewClient(server.Client(), test.ClientContent)

			err := c.Get(t.Context(), server.URL, content.Options{Response: &struct{}{}})
			require.Error(t, err)
			require.EqualError(t, err, "upstream error")
			require.Equal(t, http.StatusInternalServerError, status.Code(err))
		})
	}
}

func TestUnaryUsesDefaultMaxResponseSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.Text)
		_, _ = io.WriteString(res, "hello")
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(server.Client(), test.ClientContent.WithMaxResponseSize(0))

	err := c.Get(t.Context(), server.URL, content.Options{})
	require.NoError(t, err)
	require.Equal(t, 4*bytes.MB, bytes.DefaultSize)
}

func TestUnaryUsesMsgPack(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		var request test.Request
		require.Equal(t, media.MessagePack, req.Header.Get(http.ContentTypeKey))
		require.NoError(t, test.Encoder.Get("msgpack").Decode(req.Body, &request))
		res.Header().Set(http.ContentTypeKey, media.MessagePack+"; profile=test")
		require.NoError(t, test.Encoder.Get("msgpack").Encode(res, &test.Response{Greeting: "Hello " + request.Name}))
	}))
	t.Cleanup(server.Close)

	var response test.Response
	c := rest.NewClient(server.Client(), test.ClientContent)

	err := c.Post(t.Context(), server.URL, content.Options{
		ContentType: media.MessagePack,
		Request:     &test.Request{Name: "Bob"},
		Response:    &response,
	})
	require.NoError(t, err)
	require.Equal(t, "Hello Bob", response.Greeting)
}

func TestUnarySendsAccept(t *testing.T) {
	c := rest.NewClient(&http.Client{Transport: test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		var request test.Request
		require.Equal(t, media.JSON, req.Header.Get(http.ContentTypeKey))
		require.Equal(t, media.YAML, req.Header.Get(http.AcceptKey))
		require.NoError(t, test.Encoder.Get("json").Decode(req.Body, &request))
		body := bytes.NewBuffer(nil)
		require.NoError(t, test.Encoder.Get("yaml").Encode(body, &test.Response{Greeting: "Hello " + request.Name}))

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{http.ContentTypeKey: []string{media.YAML}},
			Body:       io.NopCloser(body),
		}, nil
	})}, test.ClientContent)

	var response test.Response
	err := c.Post(t.Context(), "http://example.com", content.Options{
		ContentType: media.JSON,
		Accept:      media.YAML,
		Request:     &test.Request{Name: "Bob"},
		Response:    &response,
	})
	require.NoError(t, err)
	require.Equal(t, "Hello Bob", response.Greeting)
}

func TestUnaryDiscardsUnknownResponseFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.JSON)
		_, _ = io.WriteString(res, `{"greeting":"Hello Bob","future":"ignored"}`)
	}))
	t.Cleanup(server.Close)

	var response test.Response
	c := rest.NewClient(server.Client(), test.ClientContent)

	err := c.Get(t.Context(), server.URL, content.Options{Response: &response})

	require.NoError(t, err)
	require.Equal(t, "Hello Bob", response.Greeting)
}

func TestUnaryDetachesRequestBodyFromResponseBuffer(t *testing.T) {
	var body io.ReadCloser
	c := rest.NewClient(&http.Client{Transport: test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		body = req.Body
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{http.ContentTypeKey: []string{media.Text}},
			Body:       io.NopCloser(strings.NewReader("response")),
		}, nil
	})}, test.ClientContent)

	err := c.Post(t.Context(), "http://example.com", content.Options{
		ContentType: media.JSON,
		Request:     &test.Request{Name: "Bob"},
	})
	require.NoError(t, err)
	require.NotNil(t, body)

	data, _, err := io.ReadAll(body)
	require.NoError(t, err)
	require.JSONEq(t, `{"Name":"Bob"}`, bytes.String(data))
}

func TestUnaryDefaultRedirectRejectsCrossOriginCredentialRoundTrip(t *testing.T) {
	var urls []string
	rt := test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		urls = append(urls, req.URL.String())
		return &http.Response{
			StatusCode: http.StatusTemporaryRedirect,
			Header:     http.Header{http.LocationKey: []string{"https://other.example.com/target"}},
			Body:       http.NoBody,
			Request:    req,
		}, nil
	})
	conn, err := transporthttp.NewClient(transporthttp.WithClientRoundTripper(authRoundTripper{RoundTripper: rt}))
	require.NoError(t, err)
	c := rest.NewClient(conn, test.ClientContent)

	err = c.Get(t.Context(), "https://example.com/start", content.Options{})

	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/start"}, urls)
}

func TestUnaryRedirectFollowAllowsExplicitCrossOriginCredentialRoundTrip(t *testing.T) {
	var urls []string
	rt := redirectingAuthRoundTripper(t, &urls, "https://other.example.com/target")
	conn, err := transporthttp.NewClient(
		transporthttp.WithClientRoundTripper(authRoundTripper{RoundTripper: rt}),
		transporthttp.WithClientRedirect(nil),
	)
	require.NoError(t, err)
	c := rest.NewClient(conn, test.ClientContent)

	err = c.Get(t.Context(), "https://example.com/start", content.Options{})

	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/start", "https://other.example.com/target"}, urls)
}

func TestUnaryRedirectSameOriginRejectsCrossOriginCredentialRoundTrip(t *testing.T) {
	var urls []string
	rt := test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		urls = append(urls, req.URL.String())
		return &http.Response{
			StatusCode: http.StatusTemporaryRedirect,
			Header:     http.Header{http.LocationKey: []string{"https://other.example.com/target"}},
			Body:       http.NoBody,
			Request:    req,
		}, nil
	})
	conn, err := transporthttp.NewClient(
		transporthttp.WithClientRoundTripper(authRoundTripper{RoundTripper: rt}),
		transporthttp.WithClientRedirect(http.SameOriginRedirect),
	)
	require.NoError(t, err)
	c := rest.NewClient(conn, test.ClientContent)

	err = c.Get(t.Context(), "https://example.com/start", content.Options{})

	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/start"}, urls)
}

func TestUnaryRedirectSameOriginAllowsSameOriginCredentialRoundTrip(t *testing.T) {
	var urls []string
	rt := redirectingAuthRoundTripper(t, &urls, "https://example.com/target")
	conn, err := transporthttp.NewClient(
		transporthttp.WithClientRoundTripper(authRoundTripper{RoundTripper: rt}),
		transporthttp.WithClientRedirect(http.SameOriginRedirect),
	)
	require.NoError(t, err)
	c := rest.NewClient(conn, test.ClientContent)

	err = c.Get(t.Context(), "https://example.com/start", content.Options{})

	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/start", "https://example.com/target"}, urls)
}

func TestUnaryRedirectIgnoreRejectsRedirectRoundTrip(t *testing.T) {
	var urls []string
	rt := test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		urls = append(urls, req.URL.String())
		return &http.Response{
			StatusCode: http.StatusTemporaryRedirect,
			Header:     http.Header{http.LocationKey: []string{"https://example.com/target"}},
			Body:       http.NoBody,
			Request:    req,
		}, nil
	})
	conn, err := transporthttp.NewClient(
		transporthttp.WithClientRoundTripper(rt),
		transporthttp.WithClientRedirect(http.IgnoreRedirect),
	)
	require.NoError(t, err)
	c := rest.NewClient(conn, test.ClientContent)

	err = c.Get(t.Context(), "https://example.com/start", content.Options{})

	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/start"}, urls)
}

func TestUnaryReturnsEncodeErrorFromNewRequest(t *testing.T) {
	enc := encoding.NewMap()
	enc.Register("json", test.NewEncoder(test.ErrFailed))
	unaryContent := unary.NewContent(enc, test.Pool)

	c := rest.NewClient(test.HTTPClient, content.NewContent(unaryContent, test.StreamContent, test.Pool))

	err := c.Post(t.Context(), "http://example.com", content.Options{ContentType: media.JSON, Request: &test.Request{Name: "Bob"}})

	require.Error(t, err)
	require.ErrorIs(t, err, test.ErrFailed)
}

func TestUnaryRejectsUnavailableRequestCodec(t *testing.T) {
	enc := encoding.NewMap()
	enc.Register("json", nil)
	unaryContent := unary.NewContent(enc, test.Pool)

	roundTripped := false
	rt := test.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
		roundTripped = true
		return nil, test.ErrFailed
	})
	c := rest.NewClient(&http.Client{Transport: rt}, content.NewContent(unaryContent, test.StreamContent, test.Pool))

	err := c.Post(t.Context(), "http://example.com", content.Options{ContentType: media.JSON, Request: &test.Request{Name: "Bob"}})

	require.ErrorIs(t, err, unary.ErrUnsupportedMedia)
	require.EqualError(t, err, "http: encode: unary: unsupported media")
	require.False(t, roundTripped)
}

func TestUnaryReturnsNewRequestError(t *testing.T) {
	c := rest.NewClient(test.HTTPClient, test.ClientContent)

	err := c.Do(t.Context(), "BAD METHOD", "http://example.com", content.Options{})

	require.Error(t, err)
}

func TestUnaryReturnsTransportError(t *testing.T) {
	rt := test.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
		return nil, test.ErrFailed
	})

	c := rest.NewClient(&http.Client{Transport: rt}, test.ClientContent)

	err := c.Get(t.Context(), "http://example.com", content.Options{})

	require.Error(t, err)
	require.ErrorIs(t, err, test.ErrFailed)
}

func TestUnaryReturnsCopyErrorFromReadResponse(t *testing.T) {
	rt := test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: &test.ErrReaderCloser{}, Request: req}, nil
	})

	c := rest.NewClient(&http.Client{Transport: rt}, test.ClientContent)

	err := c.Get(t.Context(), "http://example.com", content.Options{})

	require.Error(t, err)
	require.ErrorIs(t, err, test.ErrFailed)
}

func TestUnaryReturnsDecodeError(t *testing.T) {
	enc := encoding.NewMap()
	enc.Register("json", test.NewEncoder(test.ErrFailed))
	unaryContent := unary.NewContent(enc, test.Pool)

	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.JSON)
		_, _ = io.WriteString(res, "{}")
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(server.Client(), content.NewContent(unaryContent, test.StreamContent, test.Pool))

	var res test.Response
	err := c.Get(t.Context(), server.URL, content.Options{Response: &res})

	require.Error(t, err)
	require.ErrorIs(t, err, test.ErrFailed)
}

func TestUnaryRejectsUnavailableResponseCodec(t *testing.T) {
	enc := encoding.NewMap()
	enc.Register("json", nil)
	unaryContent := unary.NewContent(enc, test.Pool)

	server := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.ContentTypeKey, media.JSON)
		_, _ = io.WriteString(res, "{}")
	}))
	t.Cleanup(server.Close)

	c := rest.NewClient(server.Client(), content.NewContent(unaryContent, test.StreamContent, test.Pool))

	var res test.Response
	err := c.Get(t.Context(), server.URL, content.Options{Response: &res})

	require.ErrorIs(t, err, unary.ErrUnsupportedMedia)
	require.EqualError(t, err, "http: decode: unary: unsupported media")
}

func TestStreamReturnsCopyErrorFromCheckResponseStatus(t *testing.T) {
	rt := test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{http.ContentTypeKey: []string{media.Error}},
			Body:       &test.ErrReaderCloser{},
			Request:    req,
		}, nil
	})

	c := rest.NewClient(&http.Client{Transport: rt}, test.ClientContent)

	err := c.Stream(t.Context(), http.MethodGet, "http://example.com", content.Options{},
		func(_ context.Context, _ *content.ResponseStream) error {
			return nil
		})

	require.Error(t, err)
	require.ErrorIs(t, err, test.ErrFailed)
}

type authRoundTripper struct {
	http.RoundTripper
}

func (r authRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.Header.Set(http.AuthorizationKey, "Bearer secret")
	return r.RoundTripper.RoundTrip(cloned)
}

func redirectingAuthRoundTripper(t *testing.T, urls *[]string, target string) http.RoundTripper {
	t.Helper()

	return test.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		*urls = append(*urls, req.URL.String())
		if len(*urls) == 1 {
			return &http.Response{
				StatusCode: http.StatusTemporaryRedirect,
				Header:     http.Header{http.LocationKey: []string{target}},
				Body:       http.NoBody,
				Request:    req,
			}, nil
		}

		require.Equal(t, "Bearer secret", req.Header.Get(http.AuthorizationKey))
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{http.ContentTypeKey: []string{media.Text}},
			Body:       io.NopCloser(strings.NewReader("ok")),
			Request:    req,
		}, nil
	})
}
