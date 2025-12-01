package util

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL string
	HTTPAddr    string
}

func LoadConfig() *Config {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		// Default for Docker Compose setup
		dbURL = "postgres://postgres:postgres@db:5432/cardgame?sslmode=disable"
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
