package meta

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/meta"
)

const csrfTokenKey = context.Key("csrf-token")

// WithCSRFToken stores the verified session proof separately from metadata attributes.
func WithCSRFToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, csrfTokenKey, meta.Ignored(token))
}

// CSRFToken returns the verified session proof or an empty string when unset.
func CSRFToken(ctx context.Context) string {
	token, _ := ctx.Value(csrfTokenKey).(meta.Value)
	return token.Value()
}
