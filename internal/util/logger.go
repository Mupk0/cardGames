// Package util provides structured logging utilities.
package util

import (
	"context"
	"log/slog"
	"os"
	"slices"
)

var (
	// Logger is the global-structured logger instance
	Logger *slog.Logger
)

// InitLogger initializes the global structured logger.
// It uses JSON output in production and text output in development.
func InitLogger() {
	opts := &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}

	// Check if we're in development mode
	env := os.Getenv("ENV")
	if env == "" || env == "development" {
		// Use text handler for development (more readable)
		Logger = slog.New(slog.NewTextHandler(os.Stdout, opts))
	} else {
		// Use JSON handler for production (better for log aggregation)
		Logger = slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
}

// LogError logs an error with context.
func LogError(msg string, err error, fields ...any) {
	if Logger == nil {
		InitLogger()
	}
	allFields := append(fields, "error", err.Error())
	Logger.Error(msg, allFields...)
}

// LogInfo logs an info message with fields.
func LogInfo(msg string, fields ...any) {
	if Logger == nil {
		InitLogger()
	}
	Logger.Info(msg, fields...)
}

// LogWarn logs a warning message with fields.
func LogWarn(msg string, fields ...any) {
	if Logger == nil {
		InitLogger()
	}
	Logger.Warn(msg, fields...)
}

// LogDebug logs a debug message with fields.
func LogDebug(msg string, fields ...any) {
	if Logger == nil {
		InitLogger()
	}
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
