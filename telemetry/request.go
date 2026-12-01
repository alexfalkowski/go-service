package telemetry

import "github.com/alexfalkowski/go-service/v3/context"

// Request identifies an incoming request for a telemetry exclusion rule.
type Request struct {
	// Pattern is the matched HTTP route pattern. It is empty for unmatched
	// HTTP requests and for gRPC methods.
	Pattern string

	// FullMethod is the full gRPC method name, including the leading slash.
	// It is empty for HTTP requests.
	FullMethod string
}

type requestExcludedKey struct{}

// NewRequestFilter constructs a request filter with the default policy.
func NewRequestFilter() *RequestFilter {
	return &RequestFilter{}
}

// RequestFilter holds startup rules for excluding request telemetry.
// Its zero value allows requests to follow their usual telemetry policy.
type RequestFilter struct {
	rules []func(Request) bool
}

// Exclude adds a rule that suppresses routine request logs, server spans, and
// request metrics when it returns true. A nil rule is ignored. The transport
// excludes registered operations before evaluating the rules. Register rules
// before serving. Rules can run concurrently once the service starts.
func (f *RequestFilter) Exclude(rule func(Request) bool) {
	if rule != nil {
		f.rules = append(f.rules, rule)
	}
}

// Excludes reports whether any registered rule excludes req. A nil or empty
// filter excludes no requests.
func (f *RequestFilter) Excludes(req Request) bool {
	if f == nil {
		return false
	}
	for _, rule := range f.rules {
		if rule(req) {
			return true
		}
	}
	return false
}

// WithRequestExcluded marks a request context so downstream instrumentation
// can honor the transport's telemetry exclusion.
func WithRequestExcluded(ctx context.Context) context.Context {
	return context.WithValue(ctx, requestExcludedKey{}, true)
}

// IsRequestExcluded reports whether the service excluded this request. Use
// it to apply the same decision to work started from the request context.
func IsRequestExcluded(ctx context.Context) bool {
	return ctx.Value(requestExcludedKey{}) != nil
}
