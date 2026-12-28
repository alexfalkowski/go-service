package http

import "github.com/alexfalkowski/go-service/v4/strings"

// CacheControlNoStore prevents caches from storing a response.
const CacheControlNoStore = "no-store"

const (
	cacheControlNoCache = "no-cache"
	cacheControlPrivate = "private"
)

// CacheControl holds a Cache-Control header value. Its predicates check for
// individual directives without changing the value sent to the client.
type CacheControl string

// GetCacheControl combines the Cache-Control field lines in header.
func GetCacheControl(header Header) CacheControl {
	return CacheControl(strings.Join(", ", header.Values(CacheControlKey)...))
}

// String returns the Cache-Control value with its original casing and spacing.
func (c CacheControl) String() string {
	return string(c)
}

// IsEmpty reports whether the header value is empty.
func (c CacheControl) IsEmpty() bool {
	return strings.IsEmpty(c.String())
}

// IsNoStore reports whether the no-store directive is present.
func (c CacheControl) IsNoStore() bool {
	return c.hasDirective(CacheControlNoStore)
}

// IsNoCache reports whether the no-cache directive is present.
func (c CacheControl) IsNoCache() bool {
	return c.hasDirective(cacheControlNoCache)
}

// IsPrivate reports whether the private directive is present.
func (c CacheControl) IsPrivate() bool {
	return c.hasDirective(cacheControlPrivate)
}

// IsPublic reports whether the public directive is present.
func (c CacheControl) IsPublic() bool {
	return c.hasDirective("public")
}

// Set writes the original value to header. An empty value leaves header unchanged.
func (c CacheControl) Set(header Header) {
	if !c.IsEmpty() {
		header.Set(CacheControlKey, c.String())
	}
}

func (c CacheControl) hasDirective(name string) bool {
	allowFields := name == cacheControlNoCache || name == cacheControlPrivate
	for _, item := range headerItems(c.String()) {
		directive, _, qualified := strings.Cut(item, "=")
		if qualified && !allowFields {
			continue
		}
		if strings.ToLower(strings.TrimSpace(directive)) == name {
			return true
		}
	}
	return false
}

// Apply the dispatched route's policy even when serving the mux directly.
// The handler can still select a different policy before writing its response.
func (c CacheControl) handler(next Handler) Handler {
	if c.IsEmpty() {
		return next
	}
	return HandlerFunc(func(res ResponseWriter, req *Request) {
		c.Set(res.Header())
		next.ServeHTTP(res, req)
	})
}
