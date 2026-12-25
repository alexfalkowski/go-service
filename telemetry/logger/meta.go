package logger

import (
	"cmp"
	"log/slog"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/meta"
)

// Meta extracts context metadata and returns it as slog attributes.
//
// It reads metadata stored in the provided context (via the `meta` package) as string key/value attributes with no
// prefix. Standard metadata keys use snake_case; arbitrary keys are preserved.
//
// Metadata values are bounded by limit at a valid UTF-8 boundary.
//
// The returned attributes are intended to be appended to log records to provide
// consistent request/service context across log lines.
func Meta(ctx context.Context, limit meta.Limit) []slog.Attr {
	attrs := meta.Attributes(ctx, limit)
	fields := make([]slog.Attr, 0, len(attrs))
	for key, value := range attrs {
		fields = append(fields, slog.String(key, value))
	}

	return fields
}

func (l *Logger) appendAttrs(ctx context.Context, msg Message, attrs []Attr) []Attr {
	limit := cmp.Or(l.limit, meta.DefaultLimit)
	attrs = append(attrs, Meta(ctx, limit)...)
	return append(attrs, Error(msg.Error))
}
