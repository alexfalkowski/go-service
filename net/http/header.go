package http

import "github.com/alexfalkowski/go-service/v4/strings"

// ContentTypeKey is the HTTP header key used for Content-Type.
const ContentTypeKey = "Content-Type"

// AcceptKey is the HTTP header key used for Accept.
const AcceptKey = "Accept"

// AcceptLanguageKey is the HTTP header key used for Accept-Language.
const AcceptLanguageKey = "Accept-Language"

// ContentLanguageKey is the HTTP header key used for Content-Language.
const ContentLanguageKey = "Content-Language"

// VaryKey is the HTTP header key used for Vary.
const VaryKey = "Vary"

// AcceptEncodingKey is the HTTP header key used for Accept-Encoding.
const AcceptEncodingKey = "Accept-Encoding"

// AuthorizationKey is the HTTP header key used for Authorization.
const AuthorizationKey = "Authorization"

// CacheControlKey is the HTTP header key used for Cache-Control.
const CacheControlKey = "Cache-Control"

// ContentEncodingKey is the HTTP header key used for Content-Encoding.
const ContentEncodingKey = "Content-Encoding"

// ContentLengthKey is the HTTP header key used for Content-Length.
const ContentLengthKey = "Content-Length"

// ETagKey is the HTTP header key used for ETag.
const ETagKey = "ETag"

// GeolocationKey is the HTTP header key used for Geolocation.
const GeolocationKey = "Geolocation"

// HXPushURLKey is the HTTP header key used for Hx-Push-Url.
const HXPushURLKey = "Hx-Push-Url"

// HXRedirectKey is the HTTP header key used for Hx-Redirect.
const HXRedirectKey = "Hx-Redirect"

// HXRequestKey is the HTTP header key used for Hx-Request.
const HXRequestKey = "Hx-Request"

// IfModifiedSinceKey is the HTTP header key used for If-Modified-Since.
const IfModifiedSinceKey = "If-Modified-Since"

// IfNoneMatchKey is the HTTP header key used for If-None-Match.
const IfNoneMatchKey = "If-None-Match"

// LastModifiedKey is the HTTP header key used for Last-Modified.
const LastModifiedKey = "Last-Modified"

// LocationKey is the HTTP header key used for Location.
const LocationKey = "Location"

// RateLimitKey is the HTTP header key used for Ratelimit.
const RateLimitKey = "Ratelimit"

// RateLimitPolicyKey is the HTTP header key used for Ratelimit-Policy.
const RateLimitPolicyKey = "Ratelimit-Policy"

// RequestIDKey is the HTTP header key used for Request-Id.
const RequestIDKey = "Request-Id"

// RetryAfterKey is the HTTP header key used for Retry-After.
const RetryAfterKey = "Retry-After"

// ServiceVersionKey is the HTTP header key used for Service-Version.
const ServiceVersionKey = "Service-Version"

// UserAgentKey is the HTTP header key used for User-Agent.
const UserAgentKey = "User-Agent"

// WWWAuthenticateKey is the HTTP header key used for WWW-Authenticate.
const WWWAuthenticateKey = "WWW-Authenticate"

// XForwardedForKey is the HTTP header key used for X-Forwarded-For.
const XForwardedForKey = "X-Forwarded-For"

// IsHTMX reports whether req carries the Hx-Request header with the value true.
func IsHTMX(req *Request) bool {
	return req.Header.Get(HXRequestKey) == "true"
}

// headerItems splits a comma-separated HTTP field outside quoted strings.
func headerItems(header string) []string {
	var items []string

	for start := 0; ; {
		end := headerItemEnd(header[start:])
		items = append(items, strings.TrimSpace(header[start:start+end]))

		if start+end == len(header) {
			return items
		}

		start += end + 1
	}
}

func headerItemEnd(header string) int {
	quoted := false
	escaped := false

	for index := range header {
		if escaped {
			// The preceding backslash quotes this character, so it cannot change the list state.
			escaped = false
			continue
		}

		if quoted && header[index] == '\\' {
			// A quoted-pair protects the next character, including a quote or comma.
			escaped = true
			continue
		}

		if header[index] == '"' {
			// Only an unescaped quote can enter or leave a quoted parameter value.
			quoted = !quoted
			continue
		}

		if header[index] == ',' && !quoted {
			// An HTTP list comma ends an item only outside a quoted string.
			return index
		}
	}

	// Leave a single or malformed trailing item intact so the caller can accept or reject it.
	return len(header)
}
