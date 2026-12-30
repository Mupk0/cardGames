package util

import (
	"net/http"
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
	for value, want := range map[string]float64{"": 20, "0": 0, "2.5": 2.5} {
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

func TestLoadConfigFromEnv_databasePool(t *testing.T) {
	load := func(open, idle, lifetime string) (*Config, error) {
		env := map[string]string{"DB_MAX_OPEN_CONNS": open, "DB_MAX_IDLE_CONNS": idle, "DB_CONN_MAX_LIFETIME": lifetime}
		return loadConfigFromEnv(func(k string) string { return env[k] })
	}
	for _, tt := range []struct {
		open, idle, lifetime string
		wantOpen, wantIdle   int
		wantLifetime         time.Duration
	}{
		{"", "", "", 25, 25, 30 * time.Minute},
		{"40", "", "0", 40, 40, 0}, // idle follows open
		{"40", "10", "60", 40, 10, time.Minute},
	} {
		cfg, err := load(tt.open, tt.idle, tt.lifetime)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.DBMaxOpenConns != tt.wantOpen || cfg.DBMaxIdleConns != tt.wantIdle || cfg.DBConnMaxLifetime != tt.wantLifetime {
			t.Errorf("%+v: got %d, %d, %v", tt, cfg.DBMaxOpenConns, cfg.DBMaxIdleConns, cfg.DBConnMaxLifetime)
		}
	}
	for _, bad := range [][3]string{{"0", "", ""}, {"many", "", ""}, {"", "-1", ""}, {"", "", "-1"}} {
		if _, err := load(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func TestLoadConfigFromEnv_cookieSameSite(t *testing.T) {
	for _, tt := range []struct {
		value, https string
		want         http.SameSite // 0 = error
	}{
		{"", "", http.SameSiteStrictMode},
		{"Lax", "", http.SameSiteLaxMode},
		{"none", "true", http.SameSiteNoneMode},
		{"none", "", 0},
		{"other", "true", 0},
	} {
		env := map[string]string{
			"COOKIE_SAMESITE": tt.value, "HTTPS_ONLY": tt.https, "ENV": "production", "JWT_SECRET": strings.Repeat("a", 32),
		}
		cfg, err := loadConfigFromEnv(func(k string) string { return env[k] })
		if (err != nil) != (tt.want == 0) || err == nil && cfg.CookieSameSite != tt.want {
			t.Errorf("%+v: %v", tt, err)
		}
	}
}

func TestLoadConfigFromEnv_clientErrorReports(t *testing.T) {
	for value, want := range map[string]bool{"": true, "true": true, "false": false} {
		cfg, err := loadConfigFromEnv(func(k string) string { return map[string]string{"CLIENT_ERROR_REPORTS": value}[k] })
		if err != nil || cfg.ClientErrorReports != want {
			t.Errorf("CLIENT_ERROR_REPORTS=%q: %v, %v", value, cfg.ClientErrorReports, err)
		}
	}
}

func TestLoadConfigFromEnv_compression(t *testing.T) {
	for value, want := range map[string]bool{"": true, "true": true, "false": false, "0": false} {
		cfg, err := loadConfigFromEnv(func(k string) string { return map[string]string{"WS_COMPRESSION": value}[k] })
		if err != nil || cfg.WSCompression != want {
			t.Errorf("WS_COMPRESSION=%q: %v, %v", value, cfg.WSCompression, err)
		}
	}
}

func TestLoadConfigFromEnv_onlyInDevelopment(t *testing.T) {
	for _, key := range []string{"", "ENV", "ENVIRONMENT"} {
		env := map[string]string{"JWT_SECRET": strings.Repeat("a", 32)}
		if key != "" {
			env[key] = "production"
		}
		cfg, err := loadConfigFromEnv(func(k string) string { return env[k] })
		if err != nil {
			t.Fatal(err)
		}
		if want := key == ""; cfg.SwaggerUI != want || cfg.TestEnvironment != want {
			t.Errorf("%q: SwaggerUI = %v, TestEnvironment = %v, want %v", key, cfg.SwaggerUI, cfg.TestEnvironment, want)
		}
	}
}

func TestLoadConfigFromEnv_mail(t *testing.T) {
	load := func(env map[string]string) (*Config, error) {
		return loadConfigFromEnv(func(k string) string { return env[k] })
	}
	cfg, err := load(map[string]string{
		"SMTP_ADDR": "mail.example.com:587", "MAIL_FROM": "Durak <game@example.com>",
		"ALLOWED_ORIGINS": "https://game.example.com, https://other.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicURL != "https://game.example.com" {
		t.Errorf("PublicURL = %q, want the first origin", cfg.PublicURL)
	}
	for name, env := range map[string]map[string]string{
		"SMTP_ADDR":  {"SMTP_ADDR": "mail.example.com", "MAIL_FROM": "game@example.com"},
		"MAIL_FROM":  {"SMTP_ADDR": "mail.example.com:587"},
		"PUBLIC_URL": {"SMTP_ADDR": "mail.example.com:587", "MAIL_FROM": "game@example.com", "PUBLIC_URL": "game.example.com"},
	} {
		if _, err := load(env); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("wrong %s: %v", name, err)
		}
	}
}

func TestLoadConfigFromEnv_numbers(t *testing.T) {
	const s = time.Second
	for _, tt := range []struct {
		key, value string
		get        func(*Config) any
		want, def  any
	}{
		{"DB_QUERY_TIMEOUT", "3", func(c *Config) any { return c.QueryTimeout }, 3 * s, 10 * s},
		{"MAX_REQUEST_BODY_SIZE", "2048", func(c *Config) any { return c.MaxRequestBodySize }, int64(2048), int64(1 << 20)},
		{"WS_WRITE_WAIT", "3", func(c *Config) any { return c.WebSocketWriteWait }, 3 * s, 10 * s},
		{"WS_PONG_WAIT", "3", func(c *Config) any { return c.WebSocketPongWait }, 3 * s, 60 * s},
		{"WS_MAX_MESSAGE_SIZE", "2048", func(c *Config) any { return c.WebSocketMaxMessageSize }, int64(2048), int64(512)},
		{"WS_MESSAGE_BURST", "3", func(c *Config) any { return c.WSMessageBurst }, 3, 40},
		{"WS_MAX_CONN_PER_IP", "3", func(c *Config) any { return c.WSMaxConnPerIP }, 3, 50},
		{"TURN_TIMEOUT_DURATION", "3", func(c *Config) any { return c.TurnTimeoutDuration }, 3 * s, 30 * s},
		{"ACCESS_TOKEN_TTL", "3", func(c *Config) any { return c.AccessTokenTTL }, 3 * s, 15 * time.Minute},
		{"REFRESH_TOKEN_TTL", "3", func(c *Config) any { return c.RefreshTokenTTL }, 3 * s, 7 * 24 * time.Hour},
	} {
		for value, want := range map[string]any{tt.value: tt.want, "": tt.def} {
			cfg, err := loadConfigFromEnv(func(k string) string { return map[string]string{tt.key: value}[k] })
			if err != nil {
				t.Fatal(err)
			}
			if got := tt.get(cfg); got != want {
				t.Errorf("%s=%q: got %v, want %v", tt.key, value, got, want)
			}
		}
		for _, wrong := range []string{"-1", "abc", "5m"} {
			_, err := loadConfigFromEnv(func(k string) string { return map[string]string{tt.key: wrong}[k] })
			if err == nil || !strings.Contains(err.Error(), tt.key) {
				t.Errorf("%s=%q: %v", tt.key, wrong, err)
			}
		}
	}
}

func TestLoadConfigFromEnv_wrongValuesAreRefused(t *testing.T) {
	for _, tt := range [][2]string{
		{"METRICS_ADDR", "noport"}, {"BOT_OFFER_DELAY", "-1"},
		{"ENV", "prod"}, {"ENV", "Production"}, {"ENVIRONMENT", "staging"},
		{"HTTPS_ONLY", "on"}, {"HTTPS_ONLY", "true"}, // the second one needs ENV=production
		{"TRUST_PROXY", "-1"}, {"TRUST_PROXY", "nginx"}, {"DB_ALLOW_PLAINTEXT", "ok"},
		{"WS_COMPRESSION", "off"}, {"CLIENT_ERROR_REPORTS", "off"},
		{"WS_MAX_MESSAGES_PER_SEC", "-1"}, {"WS_MAX_MESSAGES_PER_SEC", "abc"}, {"WS_MAX_MESSAGES_PER_SEC", "NaN"}, {"WS_MAX_MESSAGES_PER_SEC", "Inf"},
	} {
		_, err := loadConfigFromEnv(func(k string) string { return map[string]string{tt[0]: tt[1]}[k] })
		if err == nil || !strings.Contains(err.Error(), tt[0]) {
			t.Errorf("%s=%q: %v", tt[0], tt[1], err)
		}
	}
}
