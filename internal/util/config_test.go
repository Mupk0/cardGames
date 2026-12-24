package util

import (
	"strings"
	"testing"
	"time"
)

func TestLoadConfigFromEnv_defaults(t *testing.T) {
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }
	cfg, err := loadConfigFromEnv(getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(cfg.DatabaseURL, "postgres://") {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.HTTPAddr != "0.0.0.0:8080" {
		t.Fatalf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.JWTSecret == "" {
		t.Fatal("expected default JWT secret")
	}
	if cfg.QueryTimeout != 10*time.Second {
		t.Fatalf("QueryTimeout = %v", cfg.QueryTimeout)
	}
	if cfg.WSMaxConnPerIP != 50 {
		t.Fatalf("WSMaxConnPerIP = %d", cfg.WSMaxConnPerIP)
	}
}

func TestLoadConfigFromEnv_invalidDatabaseURL(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "mysql://x"}
	getenv := func(k string) string { return env[k] }
	_, err := loadConfigFromEnv(getenv)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "invalid DATABASE_URL") {
		t.Fatalf("got %v", err)
	}
}

func TestLoadConfigFromEnv_invalidHTTPAddr(t *testing.T) {
	env := map[string]string{"HTTP_ADDR": "noport"}
	getenv := func(k string) string { return env[k] }
	_, err := loadConfigFromEnv(getenv)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadConfigFromEnv_productionRequiresJWT(t *testing.T) {
	env := map[string]string{"ENV": "production", "JWT_SECRET": ""}
	getenv := func(k string) string { return env[k] }
	_, err := loadConfigFromEnv(getenv)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadConfigFromEnv_jwtTooShort(t *testing.T) {
	env := map[string]string{"JWT_SECRET": strings.Repeat("a", 31)}
	getenv := func(k string) string { return env[k] }
	_, err := loadConfigFromEnv(getenv)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadConfigFromEnv_trustProxyAndOrigins(t *testing.T) {
	env := map[string]string{
		"TRUST_PROXY":      "true",
		"ALLOWED_ORIGINS":  " https://a.com , https://b.com ",
		"JWT_SECRET":       strings.Repeat("x", 32),
		"ACCESS_TOKEN_TTL": "120",
	}
	getenv := func(k string) string { return env[k] }
	cfg, err := loadConfigFromEnv(getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TrustedProxies != 1 {
		t.Fatalf("TrustedProxies = %d", cfg.TrustedProxies)
	}
	if len(cfg.AllowedOrigins) != 2 || cfg.AllowedOrigins[0] != "https://a.com" {
		t.Fatalf("AllowedOrigins = %#v", cfg.AllowedOrigins)
	}
	if cfg.AccessTokenTTL != 120*time.Second {
		t.Fatalf("AccessTokenTTL = %v", cfg.AccessTokenTTL)
	}
}

func TestLoadConfigFromEnv_jwtPreviousTooShort(t *testing.T) {
	env := map[string]string{
		"JWT_SECRET":          strings.Repeat("a", 32),
		"JWT_SECRET_PREVIOUS": strings.Repeat("b", 10),
	}
	getenv := func(k string) string { return env[k] }
	_, err := loadConfigFromEnv(getenv)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadConfigFromEnv_messageRateLimit(t *testing.T) {
	for value, want := range map[string]float64{"": 20, "0": 0, "2.5": 2.5, "-1": 20, "abc": 20} {
		cfg, err := loadConfigFromEnv(func(k string) string {
			if k == "WS_MAX_MESSAGES_PER_SEC" {
				return value
			}
			return ""
		})
		if err != nil {
			t.Fatal(err)
		}
		if cfg.WSMaxMessagesPerSec != want {
			t.Errorf("WS_MAX_MESSAGES_PER_SEC=%q: got %v, want %v", value, cfg.WSMaxMessagesPerSec, want)
		}
	}
}
