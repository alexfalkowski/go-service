package test

import (
	"log/slog"
	"testing"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry/errors"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
	"github.com/stretchr/testify/require"
)

var _ error = RedactedError(strings.Empty)

// RedactedError exposes its diagnostic only outside structured logs.
type RedactedError string

// Error returns the original diagnostic.
func (e RedactedError) Error() string {
	return string(e)
}

// LogValue replaces the diagnostic with a safe value.
func (RedactedError) LogValue() slog.Value {
	return slog.StringValue("redacted")
}

// CapturedRecord is a slog record captured by CaptureHandler.
type CapturedRecord struct {
	Attrs   map[string]slog.Value
	Message string
	Level   slog.Level
}

// Group returns the resolved attributes of a captured slog group.
func (r CapturedRecord) Group(name string) map[string]slog.Value {
	fields := make(map[string]slog.Value)
	if group := r.Attrs[name]; group.Kind() == slog.KindGroup {
		for _, attr := range group.Group() {
			fields[attr.Key] = attr.Value.Resolve()
		}
	}
	return fields
}

// CaptureHandler records slog records for tests.
type CaptureHandler struct {
	Records []CapturedRecord
	mu      sync.RWMutex
}

// Enabled reports whether the handler accepts records at level.
func (h *CaptureHandler) Enabled(context.Context, slog.Level) bool {
	return true
}

// Handle records a slog record.
func (h *CaptureHandler) Handle(_ context.Context, record slog.Record) error {
	attrs := make(map[string]slog.Value)
	record.Attrs(func(attr slog.Attr) bool {
		if !strings.IsEmpty(attr.Key) {
			attrs[attr.Key] = attr.Value.Resolve()
		}
		return true
	})
	h.mu.Lock()
	defer h.mu.Unlock()

	h.Records = append(h.Records, CapturedRecord{
		Level:   record.Level,
		Message: record.Message,
		Attrs:   attrs,
	})
	return nil
}

// Snapshot returns the captured records at the time of the call.
func (h *CaptureHandler) Snapshot() []CapturedRecord {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return append([]CapturedRecord(nil), h.Records...)
}

// RequireSingleRecord returns the only captured record and fails if there are none or several.
func (h *CaptureHandler) RequireSingleRecord(tb testing.TB) CapturedRecord {
	tb.Helper()

	records := h.Snapshot()
	require.Len(tb, records, 1)
	return records[0]
}

// RequireRecordWithMessage requires exactly one matching record among all captured logs.
func (h *CaptureHandler) RequireRecordWithMessage(tb testing.TB, message string) CapturedRecord {
	tb.Helper()

	var matches []CapturedRecord
	for _, record := range h.Snapshot() {
		if record.Message == message {
			matches = append(matches, record)
		}
	}

	require.Len(tb, matches, 1, "log message %q", message)
	return matches[0]
}

// WithAttrs returns a handler with attrs.
func (h *CaptureHandler) WithAttrs([]slog.Attr) slog.Handler {
	return h
}

// WithGroup returns a handler with group.
func (h *CaptureHandler) WithGroup(string) slog.Handler {
	return h
}

// NewCaptureLogger records logs with trace IDs and the default metadata limit.
// It leaves the process-wide logger unchanged.
func NewCaptureLogger() (*logger.Logger, *CaptureHandler) {
	capture := &CaptureHandler{}
	return &logger.Logger{Logger: slog.New(logger.NewTraceHandler(capture))}, capture
}

// CaptureDefaultLogger captures process-wide logs until the test ends.
func CaptureDefaultLogger(tb testing.TB) *CaptureHandler {
	tb.Helper()

	log, capture := NewCaptureLogger()
	original := slog.Default()
	slog.SetDefault(log.GetLogger())
	tb.Cleanup(func() { slog.SetDefault(original) })
	return capture
}

// NewBufferedJSONLogger writes JSON log records to the returned buffer.
func NewBufferedJSONLogger() (*logger.Logger, *bytes.Buffer) {
	var logs bytes.Buffer
	return &logger.Logger{Logger: slog.New(slog.NewJSONHandler(&logs, nil))}, &logs
}

// NewLogger constructs a test logger bound to the supplied lifecycle and logger config.
func NewLogger(lc signal.Lifecycle, config *logger.Config) (*logger.Logger, error) {
	return logger.NewLogger(logger.LoggerParams{Lifecycle: lc, Config: config, Version: Version})
}

func (w *World) registerTelemetry() {
	errors.Register(errors.NewHandler(nil))
}

func createLogger(lc signal.Lifecycle, os *options) (*logger.Logger, error) {
	if os.logger != nil {
		return os.logger, nil
	}

	var config *logger.Config
	switch os.loggerConfig {
	case "json":
		config = NewJSONLoggerConfig()
	case "text":
		config = NewTextLoggerConfig()
	case "tint":
		config = NewTintLoggerConfig()
	case "otlp":
		config = NewOTLPLoggerConfig()
	default:
		config = NewOTLPLoggerConfig()
	}

	return NewLogger(lc, config)
}
