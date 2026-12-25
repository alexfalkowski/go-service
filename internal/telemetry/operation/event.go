package operation

import (
	"log/slog"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-sync"
	"go.opentelemetry.io/otel/trace"
)

// Event stores fields for one root, shared by concurrent contributors.
type Event struct {
	fields map[string]slog.Value
	mu     sync.Mutex
	failed bool
	closed bool
}

// Add stores the most recent value of each field.
func (e *Event) Add(attrs ...slog.Attr) {
	if e == nil {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.closed {
		for _, attr := range attrs {
			e.set(attr.Key, attr.Value)
		}
	}
}

func (e *Event) set(key string, value slog.Value) {
	if strings.IsEmpty(key) {
		return
	}

	if e.fields == nil {
		e.fields = make(map[string]slog.Value)
	}

	e.fields[key] = value
}

// SetUint64 records the latest unsigned value, including a zero quota.
func (e *Event) SetUint64(key string, value uint64) {
	e.Add(slog.Uint64(key, value))
}

// Increment adds one to a counter.
func (e *Event) Increment(key string) {
	if e == nil {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.closed {
		e.increment(key)
	}
}

func (e *Event) increment(key string) {
	var count int64
	if v := e.fields[key]; v.Kind() == slog.KindInt64 {
		count = v.Int64()
	}

	e.set(key, slog.Int64Value(count+1))
}

// RecordFailure keeps a failed dependency on unsampled traces without counting another call.
func (e *Event) RecordFailure(group string) {
	if e == nil {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.closed {
		e.failure(group + ".errors")
	}
}

func (e *Event) failure(key string) {
	e.failed = true
	e.increment(key)
}

// Duration accumulates elapsed time.
func (e *Event) Duration(key string, elapsed time.Duration) {
	if e == nil {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.closed {
		e.duration(key, elapsed)
	}
}

func (e *Event) duration(key string, elapsed time.Duration) {
	d := elapsed.Duration()
	if v := e.fields[key]; v.Kind() == slog.KindDuration {
		d += v.Duration()
	}

	e.set(key, slog.DurationValue(d))
}

// Observe atomically increments counter and records the call's duration,
// failure and attributes under the same prefix. The last dot in counter
// separates the prefix from the counter name, as in "sql.queries".
func (e *Event) Observe(counter string, elapsed time.Duration, failed bool, attrs ...slog.Attr) {
	if e == nil {
		return
	}

	prefix := counter[:strings.LastIndex(counter, ".")+1]

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.closed {
		return
	}

	e.increment(counter)
	e.duration(prefix+"duration", elapsed)

	if failed {
		e.failure(prefix + "errors")
	}

	for _, attr := range attrs {
		e.set(prefix+attr.Key, attr.Value)
	}
}

// Finish seals the event and appends non-conflicting fields to the root attributes.
// Only the first caller may emit, and failed children override sampling.
func (e *Event) Finish(ctx context.Context, level slog.Level, err error, attrs []slog.Attr) ([]slog.Attr, bool) {
	e.mu.Lock()

	if e.closed {
		e.mu.Unlock()
		return nil, false
	}

	e.closed = true
	fields, childFailed := e.fields, e.failed
	e.fields = nil

	e.mu.Unlock()

	span := trace.SpanContextFromContext(ctx)
	unsampledTrace := span.IsValid() && !span.IsSampled()

	routineSuccess := !childFailed && err == nil && level < slog.LevelWarn

	if unsampledTrace && routineSuccess {
		return nil, false
	}
	if len(fields) == 0 {
		return attrs, true
	}

	return appendFields(attrs, fields), true
}

func appendFields(attrs []slog.Attr, fields map[string]slog.Value) []slog.Attr {
	for _, attr := range attrs {
		delete(fields, attr.Key)
	}

	groups := make(map[string][]slog.Attr)
	for key, value := range fields {
		// Handlers add these root fields outside the outcome's attribute list.
		root, name, grouped := strings.Cut(key, ".")
		switch root {
		case strings.Empty, slog.TimeKey, slog.LevelKey, slog.MessageKey, "id", "name", "version", "environment", "trace_id", "span_id":
			continue
		}

		if value.Kind() == slog.KindDuration {
			value = slog.StringValue(value.Duration().String())
		}

		if !grouped {
			root, name = strings.Empty, key
		}
		groups[root] = append(groups[root], slog.Attr{Key: name, Value: value})
	}

	ungrouped := groups[strings.Empty]
	delete(groups, strings.Empty)

	for _, attr := range attrs {
		delete(groups, attr.Key)
	}

	for _, attr := range ungrouped {
		if groups[attr.Key] == nil {
			attrs = append(attrs, attr)
		}
	}

	for name, group := range groups {
		attrs = append(attrs, slog.GroupAttrs(name, group...))
	}

	return attrs
}
