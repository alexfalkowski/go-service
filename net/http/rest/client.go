package rest

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/content"
)

// Options is an alias for [content.Options].
type Options = content.Options

// ResponseStream aliases [content.ResponseStream] for receive-only client calls.
type ResponseStream = content.ResponseStream

// RequestResponseStream aliases [content.RequestResponseStream] for bidirectional client calls.
type RequestResponseStream = content.RequestResponseStream

// StreamHandler aliases [content.StreamHandler] for callbacks that receive a [ResponseStream].
type StreamHandler = content.StreamHandler

// RequestStreamHandler aliases [content.RequestStreamHandler] for callbacks that use a [RequestResponseStream].
type RequestStreamHandler = content.RequestStreamHandler

// NewClient borrows httpClient and content. Configure redirects and timeouts
// on httpClient before sharing it. Streams use their caller's context for deadlines.
func NewClient(httpClient *http.Client, c *content.Content) *Client {
	return &Client{client: httpClient, content: c}
}

// Client sends REST requests to caller-supplied URLs.
type Client struct {
	client  *http.Client
	content *content.Content
}

// Do sends a single request using [content.Content.Unary].
func (c *Client) Do(ctx context.Context, method, url string, opts Options) error {
	return c.content.Unary(ctx, c.client, method, url, opts)
}

// Delete issues an HTTP DELETE request to url using opts.
//
// It is a convenience wrapper around Do.
func (c *Client) Delete(ctx context.Context, url string, opts Options) error {
	return c.Do(ctx, http.MethodDelete, url, opts)
}

// Get issues an HTTP GET request to url using opts.
//
// It is a convenience wrapper around Do.
func (c *Client) Get(ctx context.Context, url string, opts Options) error {
	return c.Do(ctx, http.MethodGet, url, opts)
}

// Post issues an HTTP POST request to url using opts.
//
// It is a convenience wrapper around Do.
func (c *Client) Post(ctx context.Context, url string, opts Options) error {
	return c.Do(ctx, http.MethodPost, url, opts)
}

// Put issues an HTTP PUT request to url using opts.
//
// It is a convenience wrapper around Do.
func (c *Client) Put(ctx context.Context, url string, opts Options) error {
	return c.Do(ctx, http.MethodPut, url, opts)
}

// Patch issues an HTTP PATCH request to url using opts.
//
// It is a convenience wrapper around Do.
func (c *Client) Patch(ctx context.Context, url string, opts Options) error {
	return c.Do(ctx, http.MethodPatch, url, opts)
}

// Stream receives a sequence of values using [content.Content.Stream].
func (c *Client) Stream(ctx context.Context, method, url string, opts Options, handler StreamHandler) error {
	return c.content.Stream(ctx, c.client, method, url, opts, handler)
}

// RequestStream sends and receives values using [content.Content.RequestStream].
func (c *Client) RequestStream(ctx context.Context, method, url string, opts Options, handler RequestStreamHandler) error {
	return c.content.RequestStream(ctx, c.client, method, url, opts, handler)
}

// StreamGet receives a streamed response to an HTTP GET request.
//
// It is a convenience wrapper around [Client.Stream].
func (c *Client) StreamGet(ctx context.Context, url string, opts Options, handler StreamHandler) error {
	return c.Stream(ctx, http.MethodGet, url, opts, handler)
}

// StreamPost issues a bidirectional streaming HTTP POST request to url using opts.
//
// It is a convenience wrapper around [Client.RequestStream].
func (c *Client) StreamPost(ctx context.Context, url string, opts Options, handler RequestStreamHandler) error {
	return c.RequestStream(ctx, http.MethodPost, url, opts, handler)
}

// StreamPut issues a bidirectional streaming HTTP PUT request to url using opts.
//
// It is a convenience wrapper around [Client.RequestStream].
func (c *Client) StreamPut(ctx context.Context, url string, opts Options, handler RequestStreamHandler) error {
	return c.RequestStream(ctx, http.MethodPut, url, opts, handler)
}

// StreamPatch issues a bidirectional streaming HTTP PATCH request to url using opts.
//
// It is a convenience wrapper around [Client.RequestStream].
func (c *Client) StreamPatch(ctx context.Context, url string, opts Options, handler RequestStreamHandler) error {
	return c.RequestStream(ctx, http.MethodPatch, url, opts, handler)
}
