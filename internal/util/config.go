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
	JWTSecretPrevious   string        // Optional previous HMAC secret for rotation (validated with kid)
	TrustProxy          bool          // If true, first X-Forwarded-For hop is used as client IP (only behind a trusted proxy)
	AllowedOrigins      []string      // Allowed CORS origins
	QueryTimeout        time.Duration // Database query timeout (default: 10s)
	MaxRequestBodySize  int64         // Maximum request body size in bytes (default: 1MB)
	// WebSocket configuration
	ReconnectGracePeriod time.Duration // Time allowed for reconnection before removing from lobby (default: 5s)
	WebSocketWriteWait   time.Duration // Time allowed to write a message to peer (default: 10s)
	WebSocketPongWait    time.Duration // Time allowed to read next pong message (default: 60s)
	WebSocketMaxMessageSize int64      // Maximum message size allowed from peer in bytes (default: 512)
	TurnTimeoutDuration  time.Duration // Maximum time a player has for their turn (default: 30s)
	// WebSocket message rate (token bucket per connection; 0 = disabled)
	WSMaxMessagesPerSec float64
	WSMessageBurst      int
	// Max concurrent WebSocket connections per client IP (0 = unlimited). Shared NAT may hit one IP — tune carefully.
	WSMaxConnPerIP int
	// Access and refresh token lifetimes
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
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
		panic("Invalid DATABASE_URL format: must start with postgres:// or postgresql://")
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

	jwtSecretPrevious := strings.TrimSpace(os.Getenv("JWT_SECRET_PREVIOUS"))
	if jwtSecretPrevious != "" && len(jwtSecretPrevious) < 32 {
		panic(fmt.Sprintf("JWT_SECRET_PREVIOUS must be at least 32 characters when set (got %d)", len(jwtSecretPrevious)))
	}

	trustProxy := false
	if v := strings.TrimSpace(os.Getenv("TRUST_PROXY")); v == "1" ||
		strings.EqualFold(v, "true") || strings.EqualFold(v, "yes") {
		trustProxy = true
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

	// WebSocket Reconnect Grace Period (default: 5 seconds)
	reconnectGracePeriod := 5 * time.Second
	if gracePeriodEnv := os.Getenv("WS_RECONNECT_GRACE_PERIOD"); gracePeriodEnv != "" {
		if gracePeriodSeconds, err := strconv.Atoi(gracePeriodEnv); err == nil && gracePeriodSeconds > 0 {
			reconnectGracePeriod = time.Duration(gracePeriodSeconds) * time.Second
		}
	}

	// WebSocket Write Wait (default: 10 seconds)
	wsWriteWait := 10 * time.Second
	if writeWaitEnv := os.Getenv("WS_WRITE_WAIT"); writeWaitEnv != "" {
		if writeWaitSeconds, err := strconv.Atoi(writeWaitEnv); err == nil && writeWaitSeconds > 0 {
			wsWriteWait = time.Duration(writeWaitSeconds) * time.Second
		}
	}

	// WebSocket Pong Wait (default: 60 seconds)
	wsPongWait := 60 * time.Second
	if pongWaitEnv := os.Getenv("WS_PONG_WAIT"); pongWaitEnv != "" {
		if pongWaitSeconds, err := strconv.Atoi(pongWaitEnv); err == nil && pongWaitSeconds > 0 {
			wsPongWait = time.Duration(pongWaitSeconds) * time.Second
		}
	}

	// WebSocket Max Message Size (default: 512 bytes)
	wsMaxMessageSize := int64(512)
	if maxMsgSizeEnv := os.Getenv("WS_MAX_MESSAGE_SIZE"); maxMsgSizeEnv != "" {
		if maxMsgSize, err := strconv.ParseInt(maxMsgSizeEnv, 10, 64); err == nil && maxMsgSize > 0 {
			wsMaxMessageSize = maxMsgSize
		}
	}

	// Turn Timeout Duration (default: 30 seconds)
	turnTimeoutDuration := 30 * time.Second
	if turnTimeoutEnv := os.Getenv("TURN_TIMEOUT_DURATION"); turnTimeoutEnv != "" {
		if turnTimeoutSeconds, err := strconv.Atoi(turnTimeoutEnv); err == nil && turnTimeoutSeconds > 0 {
			turnTimeoutDuration = time.Duration(turnTimeoutSeconds) * time.Second
		}
	}

	// WS message rate: default 20/sec, burst 40
	wsMaxMsgPerSec := 20.0
	if v := strings.TrimSpace(os.Getenv("WS_MAX_MESSAGES_PER_SEC")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 {
			wsMaxMsgPerSec = f
		}
	}
	wsMsgBurst := 40
	if v := strings.TrimSpace(os.Getenv("WS_MESSAGE_BURST")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			wsMsgBurst = n
		}
	}

	// Per-IP WebSocket connection cap (0 = unlimited). Default 50 to reduce NAT pain.
	wsMaxConnPerIP := 50
	if v := strings.TrimSpace(os.Getenv("WS_MAX_CONN_PER_IP")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			wsMaxConnPerIP = n
		}
	}

	// Access token TTL (default 15m)
	accessTTL := 15 * time.Minute
	if v := strings.TrimSpace(os.Getenv("ACCESS_TOKEN_TTL")); v != "" {
		if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
			accessTTL = time.Duration(sec) * time.Second
		}
	}

	// Refresh token TTL (default 168h = 7d)
	refreshTTL := 168 * time.Hour
	if v := strings.TrimSpace(os.Getenv("REFRESH_TOKEN_TTL")); v != "" {
		if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
			refreshTTL = time.Duration(sec) * time.Second
		}
	}

	return &Config{
		DatabaseURL:           dbURL,
		HTTPAddr:              httpAddr,
		JWTSecret:             jwtSecret,
		JWTSecretPrevious:     jwtSecretPrevious,
		TrustProxy:            trustProxy,
		AllowedOrigins:        allowedOrigins,
		QueryTimeout:          queryTimeout,
		MaxRequestBodySize:    maxRequestBodySize,
		ReconnectGracePeriod:  reconnectGracePeriod,
		WebSocketWriteWait:    wsWriteWait,
		WebSocketPongWait:     wsPongWait,
		WebSocketMaxMessageSize: wsMaxMessageSize,
		TurnTimeoutDuration:   turnTimeoutDuration,
		WSMaxMessagesPerSec:   wsMaxMsgPerSec,
		WSMessageBurst:        wsMsgBurst,
		WSMaxConnPerIP:        wsMaxConnPerIP,
		AccessTokenTTL:        accessTTL,
		RefreshTokenTTL:       refreshTTL,
	}
}
