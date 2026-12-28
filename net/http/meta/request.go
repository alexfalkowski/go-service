package meta

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/net/http"
)

const requestResponseKey = context.Key("request-response")

type requestResponse struct {
	request  *http.Request
	response http.ResponseWriter
}

// Request returns the stored *[http.Request] from ctx.
//
// It returns nil when WithRequestResponse has not been called.
func Request(ctx context.Context) *http.Request {
	requestResponse, _ := ctx.Value(requestResponseKey).(requestResponse)

	return requestResponse.request
}

// Response returns the stored [http.ResponseWriter] from ctx.
//
// It returns nil when WithRequestResponse has not been called.
func Response(ctx context.Context) http.ResponseWriter {
	requestResponse, _ := ctx.Value(requestResponseKey).(requestResponse)
	return requestResponse.response
}

// WithRequestResponse stores the HTTP request and response writer in ctx and returns the derived context.
func WithRequestResponse(ctx context.Context, req *http.Request, res http.ResponseWriter) context.Context {
	return context.WithValue(ctx, requestResponseKey, requestResponse{request: req, response: res})
}
