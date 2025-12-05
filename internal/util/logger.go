// Package util provides structured logging utilities.
package util

import (
	"context"
	"log/slog"
	"os"
)

var (
	// Logger is the global structured logger instance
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

// WithContext creates a logger with context fields.
func WithContext(ctx context.Context) *slog.Logger {
	if Logger == nil {
		InitLogger()
	}
	
	// Extract request ID from context if available
	if requestID := GetRequestID(ctx); requestID != "" {
		return Logger.With("request_id", requestID)
	}
	return Logger
}

// WithFields creates a logger with additional fields.
func WithFields(fields ...any) *slog.Logger {
	if Logger == nil {
		InitLogger()
	}
	return Logger.With(fields...)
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

