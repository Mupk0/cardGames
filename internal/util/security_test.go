package util

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func env(vars map[string]string) getenvFunc {
	return func(k string) string { return vars[k] }
}

func TestConfigJWTSecret(t *testing.T) {
	first, err := loadConfigFromEnv(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadConfigFromEnv(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if first.JWTSecret == second.JWTSecret || len(first.JWTSecret) < 32 {
		t.Errorf("without JWT_SECRET every start must use its own secret: %q, %q", first.JWTSecret, second.JWTSecret)
	}
	if _, err := loadConfigFromEnv(env(map[string]string{"ENV": "production", "JWT_SECRET": oldDefaultJWTSecret})); err == nil {
		t.Error("the publicly known secret must not be accepted in production")
	}
}

func TestConfigPlaintextDatabase(t *testing.T) {
	tests := []struct {
		url, env, allow string
		ok              bool
	}{
		{"postgres://u:p@db.example.com/x?sslmode=disable", "production", "", false},
		{"postgres://u:p@10.0.0.5:5432/x?sslmode=disable", "production", "", false},
		{"postgres://u:p@db.example.com/x?sslmode=disable", "production", "true", true},
		{"postgres://u:p@db.example.com/x?sslmode=disable", "", "", true},
		{"postgres://u:p@db.example.com/x?sslmode=require", "production", "", true},
		{"postgres://u:p@localhost/x?sslmode=disable", "production", "", true},
		{"postgres://u:p@127.0.0.1:5432/x?sslmode=disable", "production", "", true},
		{"postgres://u:p@[::1]:5432/x?sslmode=disable", "production", "", true},
	}
	for _, tt := range tests {
		_, err := loadConfigFromEnv(env(map[string]string{
			"DATABASE_URL": tt.url, "ENV": tt.env, "DB_ALLOW_PLAINTEXT": tt.allow, "JWT_SECRET": strings.Repeat("s", 32),
		}))
		if (err == nil) != tt.ok {
			t.Errorf("%+v: error %v", tt, err)
		}
	}
}

func TestConfigTrustedProxies(t *testing.T) {
	for value, want := range map[string]int{"": 0, "false": 0, "0": 0, "-1": 0, "true": 1, "yes": 1, "1": 1, "2": 2} {
		cfg, err := loadConfigFromEnv(env(map[string]string{"TRUST_PROXY": value}))
		if err != nil || cfg.TrustedProxies != want {
			t.Errorf("TRUST_PROXY=%q: %+v, %v, want %d", value, cfg, err, want)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	headers := func(https bool, path string) http.Header {
		rec := httptest.NewRecorder()
		SecurityHeadersMiddleware(https)(http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Header()
	}
	page := headers(false, "/").Get("Content-Security-Policy")
	if !strings.Contains(page, "default-src 'self'") || strings.Contains(page, "unsafe-inline") {
		t.Errorf("page policy: %q", page)
	}
	if got := headers(false, "/").Get("Permissions-Policy"); !strings.Contains(got, "camera=()") || strings.Contains(got, "wake-lock") {
		t.Errorf("permissions: %q", got)
	}
	if got := headers(false, "/swagger/index.html").Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'self' 'unsafe-inline'") {
		t.Errorf("Swagger policy: %q", got)
	}
	if got := headers(false, "/").Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTS without HTTPS: %q", got)
	}
	if got := headers(true, "/").Get("Strict-Transport-Security"); !strings.HasPrefix(got, "max-age=") {
		t.Errorf("HSTS: %q", got)
	}
}

func TestRequestIDMiddlewareReplacesUnsafeIDs(t *testing.T) {
	for _, id := range []string{"a b", "a\nb", "<script>", strings.Repeat("x", 65)} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header["X-Request-Id"] = []string{id}
		rec := httptest.NewRecorder()
		RequestIDMiddleware(http.NotFoundHandler()).ServeHTTP(rec, req)
		if got := rec.Header().Get("X-Request-ID"); got == id || !validRequestID(got) {
			t.Errorf("%q became %q", id, got)
		}
	}
}

func TestContextLogging(t *testing.T) {
	var buf bytes.Buffer
	old := Logger
	Logger = slog.New(slog.NewTextHandler(&buf, nil))
	t.Cleanup(func() { Logger = old })

	ctx := context.WithValue(context.Background(), requestIDKey, "req-1")
	LogInfoContext(WithAction(ctx, 7), "hello", "k", "v")
	if got := buf.String(); !strings.Contains(got, "k=v request_id=req-1 action=7") {
		t.Errorf("log: %q", got)
	}
}
