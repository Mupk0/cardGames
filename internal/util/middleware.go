// Package util provides HTTP middleware utilities.
package util

import (
	"context"
	"net/http"
	"strings"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/google/uuid"
)

type contextKey string

const requestIDKey contextKey = "request_id"

// validRequestID limits ids received from clients, because they end up in logs.
func validRequestID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("-_.", c) {
			return false
		}
	}
	return true
}

// RequestIDMiddleware adds a unique request ID to each HTTP request.
// The request ID is added to the response header and can be accessed via context.
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if !validRequestID(requestID) {
			requestID = uuid.New().String()
		}

		w.Header().Set("X-Request-ID", requestID)
		ctx := context.WithValue(r.Context(), requestIDKey, requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// CORSMiddleware adds CORS headers based on allowed origins from config.
func CORSMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	// Create a map for faster lookup
	originMap := make(map[string]bool)
	for _, origin := range allowedOrigins {
		originMap[origin] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")

			// Check if origin is allowed
			if origin != "" && originMap[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusOK)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitMiddleware creates a middleware that rate limits requests based on IP address, see LimitKey.
func RateLimitMiddleware(limiter *RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !limiter.Allow(LimitKey(RequestIP(r))) {
				apperr.Write(w, http.StatusTooManyRequests, apperr.New(apperr.RateLimited, "Rate limit exceeded. Please try again later."))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

const (
	// contentSecurityPolicy lets pages run only scripts and connections of this server, so an injected
	// script cannot be loaded and cannot send data elsewhere. 'self' includes ws(s) of the same host.
	contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
	// permissionsPolicy turns off what the game does not use, also for an injected script. The game does use
	// the wake lock of the screen, sound and notifications.
	permissionsPolicy = "camera=(), microphone=(), geolocation=(), payment=(), usb=()"
	// Swagger UI is a third-party page with inline scripts and styles.
	swaggerSecurityPolicy = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
)

// SecurityHeadersMiddleware adds defensive HTTP headers to every response. With https it also tells
// browsers to use only HTTPS for this host.
func SecurityHeadersMiddleware(https bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			h.Set("Permissions-Policy", permissionsPolicy)
			if strings.HasPrefix(r.URL.Path, "/swagger/") {
				h.Set("Content-Security-Policy", swaggerSecurityPolicy)
			} else {
				h.Set("Content-Security-Policy", contentSecurityPolicy)
			}
			if https {
				h.Set("Strict-Transport-Security", "max-age=31536000")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// MaxBodySizeMiddleware limits the size of request bodies to prevent abuse.
// Returns HTTP 413 (Request Entity Too Large) if body exceeds the limit.
func MaxBodySizeMiddleware(maxSize int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Limit request body size
			r.Body = http.MaxBytesReader(w, r.Body, maxSize)

			next.ServeHTTP(w, r)
		})
	}
}
