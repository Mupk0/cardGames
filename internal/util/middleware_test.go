package util

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRequestIDMiddleware_generatesID(t *testing.T) {
	var saw string
	h := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		saw, _ = r.Context().Value(requestIDKey).(string)
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if saw == "" {
		t.Fatal("expected request id in context")
	}
	if rec.Header().Get("X-Request-ID") != saw {
		t.Fatalf("header %q ctx %q", rec.Header().Get("X-Request-ID"), saw)
	}
}

func TestRequestIDMiddleware_preservesHeader(t *testing.T) {
	var saw string
	h := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		saw, _ = r.Context().Value(requestIDKey).(string)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "fixed-id")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if saw != "fixed-id" {
		t.Fatalf("got %q", saw)
	}
}

func TestCORSMiddleware_allowedOrigin(t *testing.T) {
	h := CORSMiddleware([]string{"http://localhost:3000"})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		}),
	)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("CORS header: %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestCORSMiddleware_options(t *testing.T) {
	h := CORSMiddleware([]string{"http://a"})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("next should not run for OPTIONS")
		}),
	)
	req := httptest.NewRequest(http.MethodOptions, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	SetRateLimitTrustProxy(false)
	t.Cleanup(func() { SetRateLimitTrustProxy(false) })

	lim := NewRateLimiter(2, time.Hour)
	h := RateLimitMiddleware(lim)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)
	req := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "10.0.0.1:1"
		return r
	}
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req())
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req())
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req())
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("third code = %d", rec3.Code)
	}
}

func TestMaxBodySizeMiddleware(t *testing.T) {
	h := MaxBodySizeMiddleware(10)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
		}),
	)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("short"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code %d", rec.Code)
	}
}
