// Package util provides structured logging utilities.
package util

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

// Logger is the global structured logger. It exists from the start, because the first records may be
// written concurrently.
var Logger, _ = newLogger()

// InitLogger applies the current environment and reports an invalid LOG_LEVEL.
func InitLogger() {
	var levelErr error
	Logger, levelErr = newLogger()
	if levelErr != nil {
		LogWarn("Invalid LOG_LEVEL, using info", "error", levelErr)
	}
}

// newLogger uses JSON output in production and text output in development. LOG_LEVEL is debug, info, warn
// or error.
func newLogger() (*slog.Logger, error) {
	level, err := parseLogLevel(os.Getenv("LOG_LEVEL"))
	opts := &slog.HandlerOptions{Level: level}
	if env := os.Getenv("ENV"); env == "" || env == "development" {
		return slog.New(slog.NewTextHandler(os.Stdout, opts)), err
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts)), err
}

// parseLogLevel returns the info level for an empty or invalid value.
func parseLogLevel(value string) (slog.Level, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return slog.LevelInfo, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return slog.LevelInfo, err
	}
	return level, nil
}

// LogError logs an error with context.
func LogError(msg string, err error, fields ...any) {
	allFields := append(fields, "error", err.Error())
	Logger.Error(msg, allFields...)
}

// LogInfo logs an info message with fields.
func LogInfo(msg string, fields ...any) {
	Logger.Info(msg, fields...)
}

// LogWarn logs a warning message with fields.
func LogWarn(msg string, fields ...any) {
	Logger.Warn(msg, fields...)
}

// LogDebug logs a debug message with fields.
func LogDebug(msg string, fields ...any) {
	Logger.Debug(msg, fields...)
}

const actionKey contextKey = "action"

// WithAction numbers an action within a request, e.g. a message within a WebSocket connection.
func WithAction(ctx context.Context, n int64) context.Context {
	return context.WithValue(ctx, actionKey, n)
}

// contextFields returns ids that link log records of one request (for a WebSocket: of one connection,
// and of one message in it).
func contextFields(ctx context.Context, fields []any) []any {
	if ctx == nil {
		return fields
	}
	fields = slices.Clip(fields)
	if id, ok := ctx.Value(requestIDKey).(string); ok {
		fields = append(fields, "request_id", id)
	}
	if n, ok := ctx.Value(actionKey).(int64); ok {
		fields = append(fields, "action", n)
	}
	if sc := trace.SpanContextFromContext(ctx); sc.IsSampled() {
		fields = append(fields, "trace_id", sc.TraceID().String())
	}
	return fields
}

// LogErrorContext is LogError with request ids from ctx.
func LogErrorContext(ctx context.Context, msg string, err error, fields ...any) {
	LogError(msg, err, contextFields(ctx, fields)...)
}

// LogInfoContext is LogInfo with request ids from ctx.
func LogInfoContext(ctx context.Context, msg string, fields ...any) {
	LogInfo(msg, contextFields(ctx, fields)...)
}

// LogWarnContext is LogWarn with request ids from ctx.
func LogWarnContext(ctx context.Context, msg string, fields ...any) {
	LogWarn(msg, contextFields(ctx, fields)...)
}

// LogDebugContext is LogDebug with request ids from ctx.
func LogDebugContext(ctx context.Context, msg string, fields ...any) {
	LogDebug(msg, contextFields(ctx, fields)...)
}
