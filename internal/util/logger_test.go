package util

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestParseLogLevel(t *testing.T) {
	for value, want := range map[string]slog.Level{
		"": slog.LevelInfo, "debug": slog.LevelDebug, "INFO": slog.LevelInfo, " warn ": slog.LevelWarn, "error": slog.LevelError,
	} {
		if got, err := parseLogLevel(value); err != nil || got != want {
			t.Errorf("%q: %v, %v", value, got, err)
		}
	}
	if got, err := parseLogLevel("verbose"); err == nil || got != slog.LevelInfo {
		t.Errorf("an unknown level: %v, %v", got, err)
	}
}

func TestInitLoggerUsesLogLevel(t *testing.T) {
	old := Logger
	defer func() { Logger = old }()
	t.Setenv("LOG_LEVEL", "debug")
	InitLogger()
	if !Logger.Enabled(t.Context(), slog.LevelDebug) {
		t.Error("debug records are not written")
	}
	t.Setenv("LOG_LEVEL", "error")
	InitLogger()
	if Logger.Enabled(t.Context(), slog.LevelWarn) {
		t.Error("warnings are written at the error level")
	}
}

func TestLogRecordsHaveTraceID(t *testing.T) {
	old := Logger
	defer func() { Logger = old }()
	var out bytes.Buffer
	Logger = slog.New(slog.NewTextHandler(&out, nil))

	LogInfoContext(t.Context(), "without a trace")
	if strings.Contains(out.String(), "trace_id") {
		t.Errorf("%s", out.String())
	}
	sc := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, TraceFlags: trace.FlagsSampled})
	LogInfoContext(trace.ContextWithSpanContext(context.Background(), sc), "with a trace")
	if !strings.Contains(out.String(), "trace_id="+sc.TraceID().String()) {
		t.Errorf("%s", out.String())
	}
}
