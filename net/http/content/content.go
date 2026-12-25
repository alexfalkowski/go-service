package content

import (
	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/encoding/codec"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/content/stream"
	"github.com/alexfalkowski/go-service/v4/net/http/content/unary"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-sync"
)

// Options describes the request/response payloads and media types for a single call.
//
// ContentType is used to select the request encoder via net/http/content/unary. Accept is used to request
// a distinct response media type.
// Typical values are media types like "application/json" or go-service specific protobuf media types.
//
// Request and Response are optional:
//   - If Request is non-nil, it is encoded into the request body.
//   - If Response is non-nil, it is decoded from the response body after a successful (non-error)
//     response is received.
type Options struct {
	// Request is the request payload model to encode into the request body (optional).
	Request any

	// Response is the response payload model to decode into (optional).
	// It is typically a pointer to a struct or message.
	Response any

	// ContentType is the request Content-Type used for encoding and the fallback decoder selection
	// when the response carries no Content-Type header. Accept never selects the response decoder
	// itself; it is only sent on the request, so it acts on decoding indirectly, through the
	// Content-Type the server chooses to answer with.
	ContentType string

	// Accept is the response Accept media type sent on the request.
	Accept string
}

// HasRequest reports whether a request payload is set.
func (o Options) HasRequest() bool {
	return o.Request != nil
}

// HasResponse reports whether a response payload is set.
func (o Options) HasResponse() bool {
	return o.Response != nil
}

// NewContent shares the supplied codecs and buffer pool across HTTP clients.
// The default response limit is [bytes.DefaultSize].
func NewContent(uc *unary.Content, sc *stream.Content, pool *sync.BufferPool) *Content {
	return &Content{
		unaryContent:    uc,
		streamContent:   sc,
		pool:            pool,
		maxResponseSize: bytes.DefaultSize.Bytes(),
	}
}

// Content encodes requests and decodes responses using the supplied HTTP client.
// It can be shared concurrently across transports and destinations.
type Content struct {
	unaryContent    *unary.Content
	streamContent   *stream.Content
	pool            *sync.BufferPool
	maxResponseSize int64
}

// WithMaxResponseSize returns a copy with a limit on buffered responses and
// individual streamed values. A non-positive size restores [bytes.DefaultSize].
func (c Content) WithMaxResponseSize(size bytes.Size) *Content {
	if size <= 0 {
		size = bytes.DefaultSize
	}
	c.maxResponseSize = size.Bytes()
	return &c
}

// Unary sends a single request and buffers the response before decoding it.
// It uses the supplied client's timeout, redirect policy, cookies and transport.
//
// Encoding:
//   - If opts.Request is non-nil, it is encoded into the request body using the encoder selected by
//     opts.ContentType.
//
// Request headers:
//   - The request Content-Type header is set to the negotiated media type.
//   - The request Accept header is set when opts.Accept is non-empty.
//
// Response handling:
//   - The response body is read into an internal buffer up to the configured response size limit.
//   - If the response Content-Type indicates an error payload (text/error), the body is treated as an
//     error message and returned as a net/http/status error.
//   - Otherwise, if the status code is in the 4xx/5xx range, a generic status error is returned.
//   - Otherwise, if opts.Response is non-nil, the response body is decoded into it using the encoder
//     selected by the response Content-Type (falling back to opts.ContentType).
//     Unknown response members are discarded so newer servers remain compatible with older clients.
//   - An empty successful response body is not decoded, leaving opts.Response unchanged.
//
// Notes:
//   - Callers may pass the zero Options value when no request/response bodies are needed.
//   - This method buffers response bodies in memory up to the configured limit.
func (c *Content) Unary(ctx context.Context, client *http.Client, method, url string, opts Options) error {
	request, err := c.newRequest(ctx, method, url, opts)
	if err != nil {
		return err
	}

	response, err := client.Do(request)
	if err != nil {
		return errors.Prefix("http: do", err)
	}

	defer response.Body.Close()

	responseBody := c.pool.Get()
	defer c.pool.Put(responseBody)

	if err := c.readResponse(responseBody, response.Body); err != nil {
		return err
	}

	// The server handlers return text/error to indicate an error.
	responseMedia := c.unaryContent.NewFromMedia(responseContentType(response.Header, opts))
	if err := mediaStatusError(response, responseMedia, responseBody.String()); err != nil {
		return err
	}

	if opts.HasResponse() {
		// With the default encoder registry, responseMedia.Encoder is never nil here: the only media
		// type NewFromMedia resolves without an encoder is text/error, and mediaStatusError above always
		// turns that into an error before this point. That is not a structural guarantee, though —
		// nil-registering "json" makes NewFromMedia return a non-error Media with a nil Encoder. Response
		// decoding is intentionally not subject to the request-decode policy that guards
		// Content.NewFromRequestBody (a configured response endpoint is a different trust context from
		// an inbound request body); see the decoder-bounds rule in net/http/content/unary's documentation.
		if responseMedia.Encoder == nil {
			return errors.Prefix("http: decode", unary.ErrUnsupportedMedia)
		}

		if responseBody.Len() == 0 {
			return nil
		}

		if err := responseMedia.Encoder.Decode(responseBody, opts.Response, codec.WithDiscardUnknown()); err != nil {
			return errors.Prefix("http: decode", err)
		}
	}

	return nil
}

// newRequest builds an outgoing request for method/url, encoding opts.Request (if set) into the
// request body using the encoder selected by opts.ContentType, and setting the Content-Type/Accept
// headers.
//
// Unary and Stream share this helper. RequestStream builds a pipe-backed request
// because it has no single-value body to encode upfront.
func (c *Content) newRequest(ctx context.Context, method, url string, opts Options) (*http.Request, error) {
	requestMedia := c.unaryContent.NewFromMedia(opts.ContentType)

	body := io.Reader(http.NoBody)
	if opts.HasRequest() {
		if requestMedia.Encoder == nil {
			return nil, errors.Prefix("http: encode", unary.ErrUnsupportedMedia)
		}

		var requestBody bytes.Buffer
		if err := requestMedia.Encoder.Encode(&requestBody, opts.Request); err != nil {
			return nil, errors.Prefix("http: encode", err)
		}

		// Do not use a pooled buffer for the request body: net/http may keep
		// reading it from a transport goroutine after http.Client.Do returns.
		body = bytes.NewReader(requestBody.Bytes())
	}

	request, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, errors.Prefix("http: new request", err)
	}

	request.Header.Set(http.ContentTypeKey, requestMedia.String())
	if !strings.IsEmpty(opts.Accept) {
		request.Header.Set(http.AcceptKey, opts.Accept)
	}

	return request, nil
}

func (c *Content) readResponse(buffer *bytes.Buffer, body io.Reader) error {
	_, err := buffer.ReadFrom(io.LimitReader(body, c.maxResponseSize+1))
	if err != nil {
		return errors.Prefix("http: copy", err)
	}

	if int64(buffer.Len()) > c.maxResponseSize {
		return status.SafeError(http.StatusRequestEntityTooLarge, nil)
	}

	return nil
}

// checkResponseStatus applies [mediaStatusError] to response, reading a bounded prefix of
// response.Body into a pooled buffer only when the response uses the text/error media convention.
//
// This leaves successful streaming responses untouched for the caller's decoder.
func (c *Content) checkResponseStatus(response *http.Response, opts Options) error {
	responseMedia := c.unaryContent.NewFromMedia(responseContentType(response.Header, opts))

	message := strings.Empty
	if responseMedia.IsError() {
		buffer := c.pool.Get()
		defer c.pool.Put(buffer)

		if err := c.readResponse(buffer, response.Body); err != nil {
			return err
		}

		message = buffer.String()
	}

	return mediaStatusError(response, responseMedia, message)
}

// mediaStatusError returns a [status.Error] when response indicates an error, either through the
// text/error media convention (responseMedia.IsError(), using message as the trimmed error body text)
// or a 4xx/5xx status code with no such convention. It returns nil when response is not an error by
// either signal.
//
// [Content.Unary], [Content.Stream] and [Content.RequestStream] share this check
// so all three paths interpret error media and status codes consistently.
func mediaStatusError(response *http.Response, responseMedia unary.Media, message string) error {
	if responseMedia.IsError() {
		code := response.StatusCode
		if !isErrorStatus(code) {
			code = http.StatusInternalServerError
		}

		return status.Error(code, strings.TrimSpace(message))
	}

	if isErrorStatus(response.StatusCode) {
		return status.Error(response.StatusCode, defaultErrorMessage(response.StatusCode))
	}

	return nil
}

func isErrorStatus(code int) bool {
	return code >= 400 && code <= 599
}

func defaultErrorMessage(code int) string {
	if message := http.StatusText(code); !strings.IsEmpty(message) {
		return strings.ToLower(message)
	}

	return status.DefaultMessage(code)
}

func responseContentType(header http.Header, opts Options) string {
	if contentType := header.Get(http.ContentTypeKey); !strings.IsEmpty(contentType) {
		return contentType
	}

	return opts.ContentType
}
