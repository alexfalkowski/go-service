package http

import (
	"mime"
	"strconv"

	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// AcceptItems splits an Accept header value into its items.
//
// It splits on the first unquoted comma per RFC 9110 list syntax (https://www.rfc-editor.org/rfc/rfc9110#section-5.6.1),
// so a comma inside a quoted parameter value does not split the list. A backslash inside a quoted value
// escapes the next character, including a quote or comma, per the quoted-pair rule.
//
// Surrounding whitespace around each returned item is trimmed. A malformed value (an unterminated quote)
// is returned as a single item, so AcceptItems always returns at least one item.
//
// Examples:
//
//	AcceptItems(`application/json`)                                  // ["application/json"]
//	AcceptItems(`application/json, text/html`)                       // ["application/json", "text/html"]
//	AcceptItems(`application/yaml; profile="a,b", application/toml`) // [`application/yaml; profile="a,b"`, "application/toml"]
func AcceptItems(header string) []string {
	return headerItems(header)
}

// FirstAcceptItem returns the first item of header; see [AcceptItems] for the splitting rules.
func FirstAcceptItem(header string) string {
	return strings.TrimSpace(header[:headerItemEnd(header)])
}

// IsAcceptZeroQuality reports whether item's q parameter is present and exactly zero — the RFC 9110 §12.4.2
// signal that item is not acceptable at all, distinct from a q value used only to order preference among
// otherwise-acceptable items. A missing, unparsable, or nonzero q is not zero quality; this only answers
// the exclusion question, not full quality-value ordering.
func IsAcceptZeroQuality(item string) bool {
	_, params, err := mime.ParseMediaType(item)
	if err != nil {
		return false
	}

	q, ok := params["q"]
	if !ok {
		return false
	}

	value, err := strconv.ParseFloat(q, 64)

	return err == nil && value == 0
}

// IsAcceptWildcard reports whether value is a wildcard media range — "*/*" or "type/*" — that is satisfied by
// target, a concrete media type a caller can produce: "*" matches any major type, and a concrete major
// type only matches target's own major type, so "text/*" does not satisfy an "application/x-ndjson"
// target the way "*/*" or "application/*" does.
func IsAcceptWildcard(value, target media.Type) bool {
	if value.Subtype() != "*" {
		return false
	}

	major := value.Major()

	return major == "*" || major == target.Major()
}
