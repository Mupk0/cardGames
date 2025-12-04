// Package util provides configuration loading and validation utilities.
package util

import (
	"fmt"
	"os"
	"strings"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	DatabaseURL string // PostgresSQL connection string
	HTTPAddr    string // HTTP server address (host:port)
}

// LoadConfig loads configuration from environment variables with sensible defaults.
// It validates the format of DATABASE_URL and HTTP_ADDR.
// Panics if configuration is invalid.
func LoadConfig() *Config {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		// Default for local setup
		dbURL = "postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable"
	}

	// Validate database URL format
	if !strings.HasPrefix(dbURL, "postgres://") && !strings.HasPrefix(dbURL, "postgresql://") {
		panic(fmt.Sprintf("Invalid DATABASE_URL format: must start with postgres:// or postgresql://"))
	}

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = "0.0.0.0:8080"
	}

	// Validate HTTP address format (basic check)
	if !strings.Contains(httpAddr, ":") {
		panic(fmt.Sprintf("Invalid HTTP_ADDR format: must be in format host:port, got: %s", httpAddr))
	}

	return &Config{
		DatabaseURL: dbURL,
		HTTPAddr:    httpAddr,
	}
}
