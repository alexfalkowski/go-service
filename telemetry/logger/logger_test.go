package logger_test

import (
	"log/slog"
	"testing"
	"unicode/utf8"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/context"
	tls "github.com/alexfalkowski/go-service/v4/crypto/tls/config"
	"github.com/alexfalkowski/go-service/v4/encoding/json"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry"
	"github.com/alexfalkowski/go-service/v4/telemetry/header"
	"github.com/alexfalkowski/go-service/v4/telemetry/internal/otlp"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-signal/v2/signaltest"
	"github.com/alexfalkowski/go-sync"
	"github.com/stretchr/testify/require"
)

func TestLoggerEmitsRecordsWithoutPanic(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	log, err := test.NewLogger(lc, test.NewTextLoggerConfig())
	require.NoError(t, err)

	require.NotPanics(t, func() {
		log.Log(t.Context(), logger.NewText("test"), logger.Bool("yes", true))
		log.Log(t.Context(), logger.NewMessage("test", context.Canceled), logger.Bool("yes", true))
		log.LogAttrs(t.Context(), logger.LevelInfo, logger.NewMessage("test", context.Canceled), logger.Bool("yes", true))
		log.Info("hello")
		log.Warn("hello")
		log.Error("hello")
	})
}

func TestLoggerAllowsUserLevelAttr(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	log, err := test.NewLogger(lc, test.NewJSONLoggerConfig())
	require.NoError(t, err)

	require.NotPanics(t, func() {
		log.Log(t.Context(), logger.NewText("test"), logger.String(slog.LevelKey, "user-level"))
	})
}

func TestConfigGetProtocol(t *testing.T) {
	require.Equal(t, otlp.ProtocolHTTP, (*logger.Config)(nil).GetProtocol())
	require.Equal(t, otlp.ProtocolHTTP, (&logger.Config{}).GetProtocol())
	require.Equal(t, otlp.ProtocolGRPC, (&logger.Config{Protocol: otlp.ProtocolGRPC}).GetProtocol())
}

func TestConfigRejectsNegativeHTTPTimeout(t *testing.T) {
	require.Error(t, test.Validator.Struct(&logger.Config{HTTPTimeout: -time.Second}))
}

func TestConfigGetKind(t *testing.T) {
	require.Equal(t, strings.Empty, (*logger.Config)(nil).GetKind())
	require.Equal(t, strings.Empty, (&logger.Config{}).GetKind())
	require.Equal(t, "tint", (&logger.Config{Kind: "tint"}).GetKind())
}

func TestNewDiagnosticLogger(t *testing.T) {
	tests := []struct {
		config *logger.Config
		name   string
		json   bool
	}{
		{name: "json uses json", config: &logger.Config{Kind: "json"}, json: true},
		{name: "text uses text", config: &logger.Config{Kind: "text"}, json: false},
		{name: "tint uses tint", config: &logger.Config{Kind: "tint"}, json: false},
		{name: "otlp falls back to json", config: &logger.Config{Kind: "otlp"}, json: true},
		{name: "disabled falls back to json", config: nil, json: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := os.CreateTemp(t.TempDir(), "diagnostic-*.log")
			require.NoError(t, err)

			stdout := os.Stdout
			os.Stdout = file
			t.Cleanup(func() {
				os.Stdout = stdout
				_ = file.Close()
			})

			logger.NewDiagnosticLogger(tt.config).Error("diagnostic", logger.Error(context.Canceled))

			content, err := test.FS.ReadFile(file.Name())
			require.NoError(t, err)

			require.Contains(t, bytes.String(content), "diagnostic")
			require.Contains(t, bytes.String(content), context.Canceled.Error())

			record := map[string]any{}
			if tt.json {
				require.NoError(t, json.Unmarshal(content, &record))
				require.Equal(t, "diagnostic", record["msg"])
				require.Equal(t, "error", record["level"])
				require.Equal(t, context.Canceled.Error(), record["error"])
			} else {
				require.Error(t, json.Unmarshal(content, &record))
			}
		})
	}
}

func TestMetaTruncatesLongValues(t *testing.T) {
	value := strings.Repeat("a", 2048)
	ctx := meta.WithAttributes(
		t.Context(),
		meta.WithRequestID(meta.String(value)),
	)

	attrs := logger.Meta(ctx, 7)

	require.Len(t, attrs, 1)
	require.Equal(t, meta.RequestIDKey, attrs[0].Key)
	require.Len(t, attrs[0].Value.String(), 7)

	log, capture := test.NewCaptureLogger()
	log.Log(ctx, logger.NewText("plain"))
	_, job := log.Start(ctx, "job")
	job.End()

	require.Len(t, capture.Records, 2)
	for _, record := range capture.Records {
		require.Equal(t, value[:meta.DefaultLimit], record.Attrs[meta.RequestIDKey].String())
	}
}

func TestMetaTruncatesLongValuesAtUTF8Boundary(t *testing.T) {
	ctx := meta.WithAttributes(
		t.Context(),
		meta.WithRequestID(meta.String(strings.Repeat("a", 2048))),
	)
	attrs := logger.Meta(ctx, 3)
	require.Len(t, attrs, 1)

	maxLength := len(attrs[0].Value.String())
	prefix := strings.Repeat("a", maxLength-1)

	for _, tt := range []struct {
		name  string
		value string
	}{
		{name: "followed by another rune", value: prefix + "é" + "z"},
		{name: "terminal rune", value: prefix + "é"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := meta.WithAttributes(
				t.Context(),
				meta.WithRequestID(meta.String(tt.value)),
			)

			attrs := logger.Meta(ctx, 3)
			truncated := attrs[0].Value.String()

			require.Len(t, attrs, 1)
			require.True(t, utf8.ValidString(truncated))
			require.Equal(t, prefix, truncated)
		})
	}
}

func TestTraceAddsSpanCorrelation(t *testing.T) {
	test.EnableIsolatedSpanExporter(t)

	ctx, span := tracer.GetProvider().Tracer(test.Name.String()).Start(t.Context(), "request")
	defer span.End()

	attrs := logger.Trace(ctx)
	require.Len(t, attrs, 2)

	values := make(map[string]string, len(attrs))
	for _, attr := range attrs {
		values[attr.Key] = attr.Value.String()
	}
	require.Equal(t, span.SpanContext().TraceID().String(), values["trace_id"])
	require.Equal(t, span.SpanContext().SpanID().String(), values["span_id"])
}

func TestTraceWithoutSpanReturnsNoAttrs(t *testing.T) {
	require.Empty(t, logger.Trace(t.Context()))
}

func TestTraceHandlerInjectsSpanAttributes(t *testing.T) {
	test.EnableIsolatedSpanExporter(t)

	log, capture := test.NewCaptureLogger()

	ctx, span := tracer.GetProvider().Tracer(test.Name.String()).Start(t.Context(), "request")
	defer span.End()

	log.InfoContext(ctx, "message")

	record := capture.RequireSingleRecord(t)
	require.Equal(t, span.SpanContext().TraceID().String(), record.Attrs["trace_id"].String())
	require.Equal(t, span.SpanContext().SpanID().String(), record.Attrs["span_id"].String())
}

func TestTraceHandlerWithoutSpanLeavesRecordUnchanged(t *testing.T) {
	log, capture := test.NewCaptureLogger()

	log.InfoContext(t.Context(), "message")

	record := capture.RequireSingleRecord(t)
	require.NotContains(t, record.Attrs, "trace_id")
	require.NotContains(t, record.Attrs, "span_id")
}

func TestStdoutLoggerLogsUnderSpan(t *testing.T) {
	test.EnableIsolatedSpanExporter(t)

	lc := signaltest.NewLifecycle(t)
	log, err := test.NewLogger(lc, test.NewJSONLoggerConfig())
	require.NoError(t, err)

	ctx, span := tracer.GetProvider().Tracer(test.Name.String()).Start(t.Context(), "request")
	defer span.End()

	require.NotPanics(t, func() {
		log.Log(ctx, logger.NewText("test"))
	})
}

func TestRejectsInvalidLogger(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	cfg := &logger.Config{Kind: "wrong", Level: "debug"}
	params := logger.LoggerParams{
		Lifecycle:   lc,
		Config:      cfg,
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	}

	log, err := logger.NewLogger(params)
	require.ErrorIs(t, err, logger.ErrNotFound)
	require.Nil(t, log)

	require.NotPanics(t, func() {
		log.Log(t.Context(), logger.NewText("test"), logger.Bool("yes", true))
		log.Log(t.Context(), logger.NewMessage("test", context.Canceled), logger.Bool("yes", true))
		log.LogAttrs(t.Context(), logger.LevelInfo, logger.NewMessage("test", context.Canceled), logger.Bool("yes", true))
		log.Info("hello")
		log.Warn("hello")
		log.Error("hello")
	})
}

func TestNewLoggerDisablesLoggingWhenUnconfigured(t *testing.T) {
	configured, err := test.NewLogger(signaltest.NewLifecycle(t), test.NewJSONLoggerConfig())
	require.NoError(t, err)
	require.True(t, logger.IsEnabled())

	log, err := logger.NewLogger(logger.LoggerParams{})

	require.NoError(t, err)
	require.Nil(t, log)
	require.False(t, logger.IsEnabled())
	require.Same(t, configured.GetLogger(), slog.Default())
}

func TestLogAddsMetadataAndError(t *testing.T) {
	original := slog.Default()
	enabled := logger.IsEnabled()
	log, capture := test.NewCaptureLogger()
	require.Same(t, original, slog.Default())
	require.Equal(t, enabled, logger.IsEnabled())

	ctx := meta.WithAttributes(t.Context(), meta.WithRequestID(meta.String("request-id")))

	log.Log(ctx, logger.NewText("plain"), logger.String("component", "test"))
	log.LogAttrs(ctx, logger.LevelWarn, logger.NewMessage("failed", context.Canceled), logger.String("component", "test"))

	require.Len(t, capture.Records, 2)
	require.Equal(t, slog.LevelInfo, capture.Records[0].Level)
	require.Equal(t, "plain", capture.Records[0].Message)
	require.Equal(t, "test", capture.Records[0].Attrs["component"].String())
	require.Equal(t, "request-id", capture.Records[0].Attrs[meta.RequestIDKey].String())

	require.Equal(t, slog.LevelWarn, capture.Records[1].Level)
	require.Equal(t, "failed", capture.Records[1].Message)
	require.Equal(t, "test", capture.Records[1].Attrs["component"].String())
	require.Equal(t, "request-id", capture.Records[1].Attrs[meta.RequestIDKey].String())
	require.Equal(t, context.Canceled, capture.Records[1].Attrs["error"].Any())
}

func TestNewLoggerRejectsInvalidLevel(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	cfg := &logger.Config{Kind: "text", Level: "bob"}
	params := logger.LoggerParams{
		Lifecycle:   lc,
		Config:      cfg,
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	}

	_, err := logger.NewLogger(params)
	require.ErrorIs(t, err, logger.ErrInvalidLevel)
}

func TestRejectsInvalidOTLPEndpoint(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	cfg := &logger.Config{
		Kind:     "otlp",
		Endpoint: "http://collector.example.com/v1/logs",
		Headers: header.Map{
			http.AuthorizationKey: "Bearer token",
		},
	}
	params := logger.LoggerParams{
		Lifecycle:   lc,
		Config:      cfg,
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	}

	_, err := logger.NewLogger(params)
	require.ErrorIs(t, err, otlp.ErrInsecureEndpoint)
}

func TestOTLPOverGRPCLogger(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	cfg := &logger.Config{
		Kind:     "otlp",
		Protocol: "grpc",
		Endpoint: "localhost:4317",
	}
	params := logger.LoggerParams{
		Lifecycle:   lc,
		Config:      cfg,
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	}

	log, err := logger.NewLogger(params)
	require.NoError(t, err)
	require.NotNil(t, log)
	require.NoError(t, lc.Stop(t.Context()))
}

func TestRejectsInvalidOTLPOverGRPCEndpoint(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	cfg := &logger.Config{
		Kind:     "otlp",
		Protocol: "grpc",
		Endpoint: "collector.example.com:4317",
		Headers: header.Map{
			http.AuthorizationKey: "Bearer token",
		},
	}
	params := logger.LoggerParams{
		Lifecycle:   lc,
		Config:      cfg,
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	}

	_, err := logger.NewLogger(params)
	require.ErrorIs(t, err, otlp.ErrInsecureEndpoint)
}

func TestOTLPOverGRPCLoggerWithTLSHeaders(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	cfg := &logger.Config{
		Kind:     "otlp",
		Protocol: "grpc",
		Endpoint: "collector.example.com:4317",
		TLS:      &tls.Config{ServerName: "collector.example.com"},
		Headers: header.Map{
			http.AuthorizationKey: "Bearer token",
		},
	}
	params := logger.LoggerParams{
		Lifecycle:   lc,
		Config:      cfg,
		FS:          test.FS,
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	}

	log, err := logger.NewLogger(params)
	require.NoError(t, err)
	require.NotNil(t, log)
	require.NoError(t, lc.Stop(t.Context()))
}

func TestMissingOTLPEndpointIgnoresEnv(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "http://collector.example.com/v1/logs")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://collector.example.com")

	lc := signaltest.NewLifecycle(t)
	cfg := &logger.Config{
		Kind: "otlp",
		Headers: header.Map{
			http.AuthorizationKey: "Bearer token",
		},
	}
	params := logger.LoggerParams{
		Lifecycle:   lc,
		Config:      cfg,
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	}

	_, err := logger.NewLogger(params)
	require.ErrorIs(t, err, otlp.ErrMissingEndpoint)
}

func TestOTLPOverGRPCLoggerWithBatchTuning(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	cfg := &logger.Config{
		Kind:               "otlp",
		Protocol:           "grpc",
		Endpoint:           "localhost:4317",
		BatchTimeout:       time.Second,
		ExportTimeout:      time.Second,
		MaxQueueSize:       1024,
		MaxExportBatchSize: 256,
	}
	params := logger.LoggerParams{
		Lifecycle:   lc,
		Config:      cfg,
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	}

	log, err := logger.NewLogger(params)
	require.NoError(t, err)
	require.NotNil(t, log)
	require.NoError(t, lc.Stop(t.Context()))
}

func TestOTLPLoggerUsesConfiguredLevel(t *testing.T) {
	lc := signaltest.NewLifecycle(t)
	cfg := &logger.Config{
		Kind:     "otlp",
		Level:    "error",
		Endpoint: "https://localhost:4318/v1/logs",
	}
	params := logger.LoggerParams{
		Lifecycle:   lc,
		Config:      cfg,
		ID:          test.ID,
		Name:        test.Name,
		Version:     test.Version,
		Environment: test.Environment,
	}

	log, err := logger.NewLogger(params)
	require.NoError(t, err)

	ctx := t.Context()
	require.False(t, log.Enabled(ctx, slog.LevelInfo))
	require.False(t, log.Enabled(ctx, slog.LevelWarn))
	require.True(t, log.Enabled(ctx, slog.LevelError))

	child := log.With("component", "test").WithGroup("otlp")
	require.False(t, child.Enabled(ctx, slog.LevelWarn))
	require.True(t, child.Enabled(ctx, slog.LevelError))
	require.NotPanics(t, func() {
		child.ErrorContext(ctx, "exported")
	})
}

func TestOperationCollectsConcurrentWorkOnce(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	ctx, root := log.Start(t.Context(), "root")
	child, nested := log.Start(ctx, "child")
	logger.Add(child, logger.String("job", "old"), logger.String("job", "new"), logger.String("duration", "bad"))
	nested.End()
	require.Empty(t, capture.Records)

	var group sync.WaitGroup
	for range 100 {
		group.Go(func() {
			logger.Increment(child, "items.count")
			logger.Duration(child, "items.duration", time.Millisecond)
			logger.Observe(child, "items.fetch", time.Millisecond, nil)
		})
	}
	group.Wait()
	root.End()
	logger.Increment(child, "items.count")
	root.EndWithError(context.Canceled)

	record := capture.RequireSingleRecord(t)
	require.Equal(t, "root", record.Message)
	require.Equal(t, "new", record.Attrs["job"].String())
	require.NotEqual(t, "bad", record.Attrs["duration"].String())
	items := record.Group("items")
	require.Equal(t, int64(100), items["count"].Int64())
	require.Equal(t, "100ms", items["duration"].String())
	require.Equal(t, int64(100), items["fetch.calls"].Int64())
	require.Equal(t, "100ms", items["fetch.duration"].String())
}

func TestOperationPreservesRootFields(t *testing.T) {
	var logs bytes.Buffer
	handler := logger.NewTraceHandler(slog.NewJSONHandler(&logs, nil))
	log := &logger.Logger{Logger: slog.New(handler).With("id", "instance", "name", "orders", "version", "v1", "environment", "test")}
	ctx := test.WithUnsampledRemoteParent(t.Context())
	ctx, job := log.Start(ctx, "reconcile")

	logger.Add(ctx, logger.String("time", "later"), logger.String("level", "info"), logger.String("msg", "step"),
		logger.String("id", "other"), logger.String("name", "item"), logger.String("version", "v2"),
		logger.String("environment", "prod"), logger.String("trace_id", "other"), logger.String("span_id", "other"))
	logger.Increment(ctx, "level.count")
	logger.Increment(ctx, "id.count")
	logger.Increment(ctx, "trace_id.count")
	logger.Add(ctx, logger.String("item.label", "book"))
	job.EndWithError(context.Canceled)

	record := logs.String()
	for _, key := range []string{"time", "level", "msg", "id", "name", "version", "environment", "trace_id", "span_id"} {
		require.Equal(t, 1, strings.Count(record, `"`+key+`":`), "root key %s", key)
	}
	require.Contains(t, record, `"level":"ERROR"`)
	require.Contains(t, record, `"msg":"reconcile"`)
	require.Contains(t, record, `"item":{"label":"book"}`)
}

func TestUnsampledSuccessSkipsSummaryAndKeepsExplicitLogs(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	ctx, job := log.Start(test.WithUnsampledRemoteParent(t.Context()), "dropped")

	logger.Observe(ctx, "upstream", time.Second, nil, logger.String("result", "ok"))
	log.Log(ctx, logger.NewText("audit"))
	job.End()

	require.Equal(t, "audit", capture.RequireSingleRecord(t).Message)
}

func TestUnsampledOperationLogsFailure(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	_, job := log.Start(test.WithUnsampledRemoteParent(t.Context()), "failed")

	job.EndWithError(context.Canceled)

	record := capture.RequireSingleRecord(t)
	require.Equal(t, logger.LevelError, record.Level)
	require.Equal(t, context.Canceled.Error(), record.Attrs["error"].String())
}

func TestUnsampledOperationLogsFailedCallAfterSuccessfulFallback(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	ctx, job := log.Start(test.WithUnsampledRemoteParent(t.Context()), "fallback")

	logger.Observe(ctx, "upstream", time.Second, context.DeadlineExceeded)
	logger.Observe(ctx, "upstream", time.Second, nil, logger.String("fallback", "replica"))
	job.End()

	record := capture.RequireSingleRecord(t)
	upstream := record.Group("upstream")
	require.Equal(t, int64(1), upstream["errors"].Int64())
	require.Equal(t, int64(2), upstream["calls"].Int64())
	require.Equal(t, "2s", upstream["duration"].String())
	require.Equal(t, "replica", upstream["fallback"].String())
	require.NotContains(t, upstream, "error")
	require.NotContains(t, record.Attrs, "error")
}

func TestSampledOperationLogsSuccessWithTraceID(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	ctx := test.WithSampledRemoteParent(t.Context())
	_, job := log.Start(ctx, "sampled")

	job.End()

	record := capture.RequireSingleRecord(t)
	require.Equal(t, "sampled", record.Message)
	require.Equal(t, tracer.SpanContextFromContext(ctx).TraceID().String(), record.Attrs["trace_id"].String())
}

func TestOperationExclusions(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	server := log.StartServerOperation(t.Context())
	client := log.StartClientOperation(server)
	logger.Increment(client, "visible")

	excluded := telemetry.WithRequestExcluded(client)
	require.False(t, logger.HasOperation(log.StartServerOperation(excluded)))
	require.False(t, logger.HasOperation(log.StartClientOperation(excluded)))
	logger.Increment(excluded, "hidden")
	_, skipped := log.Start(excluded, "skipped")
	skipped.End()

	log.LogOutcome(server, logger.LevelInfo, logger.NewText("request"))
	record := capture.RequireSingleRecord(t)
	require.Equal(t, int64(1), record.Attrs["visible"].Int64())
	require.NotContains(t, record.Attrs, "hidden")
}

func TestOperationPreservesPanic(t *testing.T) {
	log, capture := test.NewCaptureLogger()
	require.PanicsWithValue(t, "boom", func() {
		_, job := log.Start(t.Context(), "job")
		defer job.End()
		panic("boom")
	})
	record := capture.RequireSingleRecord(t)
	require.Equal(t, logger.LevelError, record.Level)
	require.Contains(t, record.Attrs["error"].String(), "boom")
}
