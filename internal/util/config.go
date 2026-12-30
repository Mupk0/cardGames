// Package util provides configuration loading and validation utilities.
package util

import (
	"crypto/rand"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	DatabaseURL             string        // PostgresSQL connection string
	HTTPAddr                string        // HTTP server address (host:port)
	MetricsAddr             string        // Address of the separate server with /metrics (empty = disabled)
	JWTSecret               string        // JWT secret key for token signing
	JWTSecretPrevious       string        // Optional previous HMAC secret for rotation (validated with kid)
	TrustedProxies          int           // Number of trusted reverse proxies that append to X-Forwarded-For (0 = ignore the header)
	HTTPSOnly               bool          // The site is served over HTTPS (by a proxy): send HSTS and mark cookies as Secure
	AllowedOrigins          []string      // Allowed CORS origins
	QueryTimeout            time.Duration // Database query timeout (default: 10s)
	DBMaxOpenConns          int           // Maximum number of database connections (default: 25)
	DBMaxIdleConns          int           // Connections kept open when idle (default: DBMaxOpenConns)
	DBConnMaxLifetime       time.Duration // Age at which a database connection is replaced (default: 30m, 0 = never)
	CookieSameSite          http.SameSite // SameSite of the refresh cookie (default: Strict)
	MaxRequestBodySize      int64         // Maximum request body size in bytes (default: 1MB)
	WebSocketWriteWait      time.Duration // Time allowed to write a message to peer (default: 10s)
	WebSocketPongWait       time.Duration // Time allowed to read next pong message (default: 60s)
	WebSocketMaxMessageSize int64         // Maximum message size allowed from peer in bytes (default: 512)
	TurnTimeoutDuration     time.Duration // Maximum time a player has for their turn (default: 30s)
	BotOfferDelay           time.Duration // How long a player searches before the bot is offered; 0 = never (default: 60s)
	// WebSocket message rate (token bucket per connection; 0 = disabled)
	WSMaxMessagesPerSec float64
	WSMessageBurst      int
	// Max concurrent WebSocket connections per client IP (0 = unlimited). Shared NAT may hit one IP — tune carefully.
	WSMaxConnPerIP int
	WSCompression  bool // Compress large outgoing messages (default: true)
	// Accept error reports of the web client and write them to the log (default: true)
	ClientErrorReports bool
	// Serve Swagger UI. Never in production: players do not need the description of the API
	SwaggerUI bool
	// Not production: without SMTP letters are written to the log
	TestEnvironment bool
	// Access and refresh token lifetimes
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	// Mail server for password resets. Without SMTPAddr letters are not sent
	SMTPAddr     string
	SMTPUsername string
	SMTPPassword string
	MailFrom     string // Sender of the letters: an address, with or without a name
	PublicURL    string // Address of the web client for links in letters, without a slash at the end
}

// oldDefaultJWTSecret used to be the built-in secret.
const oldDefaultJWTSecret = "your-secret-key-change-in-production"

// envBool reads a switch.
func envBool(getenv getenvFunc, key string, def bool) (bool, error) {
	switch v := strings.ToLower(strings.TrimSpace(getenv(key))); v {
	case "":
		return def, nil
	case "1", "true", "yes":
		return true, nil
	case "0", "false", "no":
		return false, nil
	default:
		return false, fmt.Errorf("invalid %s: must be true or false, got: %s", key, v)
	}
}

// envSeconds reads a duration of at least one second.
func envSeconds(getenv getenvFunc, key string, def time.Duration) (time.Duration, error) {
	n, err := envInt(getenv, key, int(def/time.Second), 1)
	return time.Duration(n) * time.Second, err
}

// isProduction reads ENV and ENVIRONMENT. A mistake in them would turn off the checks of production silently.
func isProduction(getenv getenvFunc) (bool, error) {
	production := false
	for _, key := range []string{"ENV", "ENVIRONMENT"} {
		switch v := getenv(key); v {
		case "", "development":
		case "production":
			production = true
		default:
			return false, fmt.Errorf("invalid %s: must be production or development, got: %s", key, v)
		}
	}
	return production, nil
}

// isPlaintextRemoteDB reports whether the connection to a database on another host is not encrypted.
func isPlaintextRemoteDB(dbURL string) bool {
	u, err := url.Parse(dbURL)
	if err != nil || u.Query().Get("sslmode") != "disable" {
		return false
	}
	host := u.Hostname()
	if host == "" || host == "localhost" {
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || !ip.IsLoopback()
}

// getenvFunc resolves one environment variable by key (e.g. os.Getenv).
type getenvFunc func(key string) string

// envInt reads a whole number that is not less than minimum.
func envInt(getenv getenvFunc, key string, def, minimum int) (int, error) {
	v := strings.TrimSpace(getenv(key))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minimum {
		return 0, fmt.Errorf("invalid %s: must be a whole number, at least %d, got: %s", key, minimum, v)
	}
	return n, nil
}

// loadConfigFromEnv builds configuration from getenv. It returns an error when
// values are invalid (same conditions LoadConfig previously panicked on).
func loadConfigFromEnv(getenv getenvFunc) (*Config, error) {
	dbURL := getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable"
		// Intentional dev-only default — production must set DATABASE_URL explicitly.
	}

	if !strings.HasPrefix(dbURL, "postgres://") && !strings.HasPrefix(dbURL, "postgresql://") {
		return nil, fmt.Errorf("invalid DATABASE_URL format: must start with postgres:// or postgresql://")
	}

	httpAddr := getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = "0.0.0.0:8080"
	}

	if !strings.Contains(httpAddr, ":") {
		return nil, fmt.Errorf("invalid HTTP_ADDR format: must be in format host:port, got: %s", httpAddr)
	}

	metricsAddr := strings.TrimSpace(getenv("METRICS_ADDR"))
	if metricsAddr != "" && !strings.Contains(metricsAddr, ":") {
		return nil, fmt.Errorf("invalid METRICS_ADDR format: must be in format host:port, got: %s", metricsAddr)
	}

	jwtSecret := getenv("JWT_SECRET")
	production, err := isProduction(getenv)
	if err != nil {
		return nil, err
	}

	if jwtSecret == "" {
		if production {
			return nil, fmt.Errorf("JWT_SECRET environment variable is required in production")
		}
		// A fixed default would be known to anyone who has seen the code.
		jwtSecret = rand.Text() + rand.Text()
		LogWarn("JWT_SECRET is not set: using a random one, access tokens will not survive a restart")
	} else {
		if len(jwtSecret) < 32 {
			return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters (got %d)", len(jwtSecret))
		}
	}

	if production && jwtSecret == oldDefaultJWTSecret {
		return nil, fmt.Errorf("JWT_SECRET is the publicly known example value; generate a random one")
	}

	allowPlaintext, err := envBool(getenv, "DB_ALLOW_PLAINTEXT", false)
	if err != nil {
		return nil, err
	}
	if production && !allowPlaintext && isPlaintextRemoteDB(dbURL) {
		return nil, fmt.Errorf("DATABASE_URL has sslmode=disable for a remote host: use sslmode=require or verify-full, or set DB_ALLOW_PLAINTEXT=true if the network is trusted")
	}

	jwtSecretPrevious := strings.TrimSpace(getenv("JWT_SECRET_PREVIOUS"))
	if jwtSecretPrevious != "" && len(jwtSecretPrevious) < 32 {
		return nil, fmt.Errorf("JWT_SECRET_PREVIOUS must be at least 32 characters when set (got %d)", len(jwtSecretPrevious))
	}

	trustedProxies := 0
	if on, err := envBool(getenv, "TRUST_PROXY", false); err == nil {
		if on {
			trustedProxies = 1
		}
	} else if trustedProxies, err = envInt(getenv, "TRUST_PROXY", 0, 0); err != nil {
		return nil, err
	}

	allowedOrigins := []string{"http://localhost:8080", "http://127.0.0.1:8080"}
	if originsEnv := getenv("ALLOWED_ORIGINS"); originsEnv != "" {
		allowedOrigins = strings.Split(originsEnv, ",")
		for i, origin := range allowedOrigins {
			allowedOrigins[i] = strings.TrimSpace(origin)
		}
	}

	queryTimeout, err := envSeconds(getenv, "DB_QUERY_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}

	dbMaxOpen, err := envInt(getenv, "DB_MAX_OPEN_CONNS", 25, 1)
	if err != nil {
		return nil, err
	}
	dbMaxIdle, err := envInt(getenv, "DB_MAX_IDLE_CONNS", dbMaxOpen, 0)
	if err != nil {
		return nil, err
	}
	dbLifetime, err := envInt(getenv, "DB_CONN_MAX_LIFETIME", 30*60, 0)
	if err != nil {
		return nil, err
	}

	httpsOnly, err := envBool(getenv, "HTTPS_ONLY", false)
	if err != nil {
		return nil, err
	}
	switch {
	case httpsOnly && !production:
		return nil, fmt.Errorf("HTTPS_ONLY=true requires ENV=production: otherwise Swagger UI is public and letters with their links go to the log")
	case production && !httpsOnly:
		LogWarn("HTTPS_ONLY is not set: the refresh cookie can be sent without encryption")
	case httpsOnly && trustedProxies == 0:
		LogWarn("TRUST_PROXY is not set: behind a proxy all players share the limits of one address")
	}
	sameSite := http.SameSiteStrictMode
	switch v := strings.ToLower(strings.TrimSpace(getenv("COOKIE_SAMESITE"))); v {
	case "", "strict":
	case "lax":
		sameSite = http.SameSiteLaxMode
	case "none":
		if !httpsOnly {
			return nil, fmt.Errorf("COOKIE_SAMESITE=none requires HTTPS_ONLY=true: browsers reject such cookies without Secure")
		}
		sameSite = http.SameSiteNoneMode
	default:
		return nil, fmt.Errorf("invalid COOKIE_SAMESITE: must be strict, lax or none, got: %s", v)
	}

	maxRequestBodySize, err := envInt(getenv, "MAX_REQUEST_BODY_SIZE", 1024*1024, 1)
	if err != nil {
		return nil, err
	}
	wsWriteWait, err := envSeconds(getenv, "WS_WRITE_WAIT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	wsPongWait, err := envSeconds(getenv, "WS_PONG_WAIT", 60*time.Second)
	if err != nil {
		return nil, err
	}
	wsMaxMessageSize, err := envInt(getenv, "WS_MAX_MESSAGE_SIZE", 512, 1)
	if err != nil {
		return nil, err
	}
	turnTimeoutDuration, err := envSeconds(getenv, "TURN_TIMEOUT_DURATION", 30*time.Second)
	if err != nil {
		return nil, err
	}
	botOfferDelay, err := envInt(getenv, "BOT_OFFER_DELAY", 60, 0)
	if err != nil {
		return nil, err
	}

	wsMaxMsgPerSec := 20.0
	if v := strings.TrimSpace(getenv("WS_MAX_MESSAGES_PER_SEC")); v != "" {
		wsMaxMsgPerSec, err = strconv.ParseFloat(v, 64)
		if err != nil || !(wsMaxMsgPerSec >= 0) || math.IsInf(wsMaxMsgPerSec, 0) { // NaN is not >= 0
			return nil, fmt.Errorf("invalid WS_MAX_MESSAGES_PER_SEC: must be a number, at least 0, got: %s", v)
		}
	}
	wsMsgBurst, err := envInt(getenv, "WS_MESSAGE_BURST", 40, 1)
	if err != nil {
		return nil, err
	}
	wsMaxConnPerIP, err := envInt(getenv, "WS_MAX_CONN_PER_IP", 50, 0)
	if err != nil {
		return nil, err
	}
	wsCompression, err := envBool(getenv, "WS_COMPRESSION", true)
	if err != nil {
		return nil, err
	}
	clientErrorReports, err := envBool(getenv, "CLIENT_ERROR_REPORTS", true)
	if err != nil {
		return nil, err
	}
	accessTTL, err := envSeconds(getenv, "ACCESS_TOKEN_TTL", 15*time.Minute)
	if err != nil {
		return nil, err
	}
	refreshTTL, err := envSeconds(getenv, "REFRESH_TOKEN_TTL", 7*24*time.Hour)
	if err != nil {
		return nil, err
	}

	smtpAddr := strings.TrimSpace(getenv("SMTP_ADDR"))
	mailFrom := strings.TrimSpace(getenv("MAIL_FROM"))
	publicURL := strings.TrimSpace(getenv("PUBLIC_URL"))
	if publicURL == "" {
		publicURL = allowedOrigins[0]
	}
	publicURL = strings.TrimRight(publicURL, "/")
	if smtpAddr != "" {
		if _, _, err := net.SplitHostPort(smtpAddr); err != nil {
			return nil, fmt.Errorf("invalid SMTP_ADDR format: must be in format host:port, got: %s", smtpAddr)
		}
		if _, err := mail.ParseAddress(mailFrom); err != nil {
			return nil, fmt.Errorf("MAIL_FROM must be an email address when SMTP_ADDR is set, got: %q", mailFrom)
		}
		if u, err := url.Parse(publicURL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, fmt.Errorf("invalid PUBLIC_URL (by default the first of ALLOWED_ORIGINS): must start with http:// or https://, got: %q", publicURL)
		}
	}

	return &Config{
		DatabaseURL:             dbURL,
		HTTPAddr:                httpAddr,
		MetricsAddr:             metricsAddr,
		JWTSecret:               jwtSecret,
		JWTSecretPrevious:       jwtSecretPrevious,
		TrustedProxies:          trustedProxies,
		HTTPSOnly:               httpsOnly,
		CookieSameSite:          sameSite,
		DBMaxOpenConns:          dbMaxOpen,
		DBMaxIdleConns:          dbMaxIdle,
		DBConnMaxLifetime:       time.Duration(dbLifetime) * time.Second,
		WSCompression:           wsCompression,
		ClientErrorReports:      clientErrorReports,
		SwaggerUI:               !production,
		TestEnvironment:         !production,
		AllowedOrigins:          allowedOrigins,
		QueryTimeout:            queryTimeout,
		MaxRequestBodySize:      int64(maxRequestBodySize),
		WebSocketWriteWait:      wsWriteWait,
		WebSocketPongWait:       wsPongWait,
		WebSocketMaxMessageSize: int64(wsMaxMessageSize),
		TurnTimeoutDuration:     turnTimeoutDuration,
		BotOfferDelay:           time.Duration(botOfferDelay) * time.Second,
		WSMaxMessagesPerSec:     wsMaxMsgPerSec,
		WSMessageBurst:          wsMsgBurst,
		WSMaxConnPerIP:          wsMaxConnPerIP,
		AccessTokenTTL:          accessTTL,
		RefreshTokenTTL:         refreshTTL,
		SMTPAddr:                smtpAddr,
		SMTPUsername:            getenv("SMTP_USERNAME"),
		SMTPPassword:            getenv("SMTP_PASSWORD"),
		MailFrom:                mailFrom,
		PublicURL:               publicURL,
	}, nil
}

// LoadConfig loads configuration from environment variables with sensible defaults.
// Panics if a value is invalid: a default used instead could silently turn off a protection.
func LoadConfig() *Config {
	cfg, err := loadConfigFromEnv(os.Getenv)
	if err != nil {
		panic(err)
	}
	return cfg
}
