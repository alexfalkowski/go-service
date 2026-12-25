package rpc

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/encoding/proto"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/content"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/url"
	"github.com/alexfalkowski/go-service/v4/reflect"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// ErrInvalidRequest is returned when the request payload is nil.
var ErrInvalidRequest = errors.New("rpc: invalid request")

// ErrInvalidResponse is returned when the response target is nil.
var ErrInvalidResponse = errors.New("rpc: invalid response")

// NewClient borrows httpClient and content for RPC requests. Configure timeouts
// and redirects on httpClient before sharing it. Post appends the method path to url.
func NewClient(url string, httpClient *http.Client, c *content.Content, opts ...ClientOption) *Client {
	options := options(opts...)

	return &Client{client: httpClient, content: c, url: url, contentType: options.contentType, accept: options.accept}
}

// Client is an RPC client that issues POST requests using the configured content codecs.
type Client struct {
	client      *http.Client
	content     *content.Content
	contentType string
	accept      string
	url         string
}

// Post issues an RPC-style HTTP POST request to c.url+path.
// It preserves the caller's RPC method and URL template for telemetry. When both are absent,
// it infers an RPC method from a path such as "/greet.v1.Greeter/SayHello".
//
// Request/response validation:
//   - returns ErrInvalidRequest when req is nil
//   - returns ErrInvalidResponse when res is nil
//
// Content-Type behavior:
// The request Content-Type is set to c.contentType and selects the request encoder via the
// shared content registry. It is also the fallback response decoder when the response has
// no Content-Type. When configured, Accept is sent as the response media preference.
//
// The res parameter is typically a pointer to the destination value (for example *MyResponse).
func (c *Client) Post(ctx context.Context, path string, req, res any) error {
	if reflect.IsNil(req) {
		return ErrInvalidRequest
	}
	if reflect.IsNil(res) {
		return ErrInvalidResponse
	}

	opts := content.Options{ContentType: c.contentType, Accept: c.accept, Request: req, Response: res}
	return c.content.Unary(withInferredRPCMethod(ctx, path), c.client, http.MethodPost, c.url+path, opts)
}

func withInferredRPCMethod(ctx context.Context, path string) context.Context {
	if !strings.IsEmpty(meta.RPCMethod(ctx)) || !strings.IsEmpty(meta.URLTemplate(ctx)) {
		return ctx
	}

	route, err := url.Parse(path)
	if err != nil {
		return ctx
	}
	fullMethod := strings.Concat("/", strings.TrimPrefix(route.EscapedPath(), "/"))
	service, method, ok := url.SplitPath(fullMethod)
	if ok && proto.FullName(service).IsValid() && proto.Name(method).IsValid() {
		return meta.WithRPCMethod(ctx, fullMethod)
	}
	return ctx
}
