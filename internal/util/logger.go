// Package util provides structured logging utilities.
package util

import (
	"log/slog"
	"os"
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
