// Package util provides configuration loading and validation utilities.
package util

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	DatabaseURL         string        // PostgresSQL connection string
	HTTPAddr            string        // HTTP server address (host:port)
	JWTSecret           string        // JWT secret key for token signing
	AllowedOrigins      []string      // Allowed CORS origins
	QueryTimeout        time.Duration // Database query timeout (default: 10s)
	MaxRequestBodySize  int64         // Maximum request body size in bytes (default: 1MB)
}

// LoadConfig loads configuration from environment variables with sensible defaults.
// It validates the format of DATABASE_URL, HTTP_ADDR, and JWT_SECRET.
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

	// JWT Secret validation
	jwtSecret := os.Getenv("JWT_SECRET")
	isProduction := os.Getenv("ENV") == "production" || os.Getenv("ENVIRONMENT") == "production"
	
	if jwtSecret == "" {
		if isProduction {
			panic("JWT_SECRET environment variable is required in production")
		}
		// Default for development only
		jwtSecret = "your-secret-key-change-in-production"
		fmt.Println("⚠️  WARNING: Using default JWT_SECRET. Set JWT_SECRET environment variable in production!")
	} else {
		// Validate JWT secret strength
		if len(jwtSecret) < 32 {
			panic(fmt.Sprintf("JWT_SECRET must be at least 32 characters (got %d)", len(jwtSecret)))
		}
	}

	// CORS Allowed Origins
	allowedOrigins := []string{"http://localhost:8080", "http://127.0.0.1:8080"}
	if originsEnv := os.Getenv("ALLOWED_ORIGINS"); originsEnv != "" {
		allowedOrigins = strings.Split(originsEnv, ",")
		// Trim whitespace from each origin
		for i, origin := range allowedOrigins {
			allowedOrigins[i] = strings.TrimSpace(origin)
		}
	}

	// Database Query Timeout (default: 10 seconds)
	queryTimeout := 10 * time.Second
	if timeoutEnv := os.Getenv("DB_QUERY_TIMEOUT"); timeoutEnv != "" {
		if timeoutSeconds, err := strconv.Atoi(timeoutEnv); err == nil && timeoutSeconds > 0 {
			queryTimeout = time.Duration(timeoutSeconds) * time.Second
		}
	}

	// Max Request Body Size (default: 1MB)
	maxRequestBodySize := int64(1024 * 1024) // 1MB
	if sizeEnv := os.Getenv("MAX_REQUEST_BODY_SIZE"); sizeEnv != "" {
		if sizeBytes, err := strconv.ParseInt(sizeEnv, 10, 64); err == nil && sizeBytes > 0 {
			maxRequestBodySize = sizeBytes
		}
	}

	return &Config{
		DatabaseURL:        dbURL,
		HTTPAddr:           httpAddr,
		JWTSecret:          jwtSecret,
		AllowedOrigins:     allowedOrigins,
		QueryTimeout:       queryTimeout,
		MaxRequestBodySize: maxRequestBodySize,
	}
}
