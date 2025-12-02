// Package auth provides JWT authentication middleware for protecting HTTP routes.
package auth

import (
	"encoding/json"
	"net/http"
)

// JWTMiddleware validates JWT tokens from the Authorization header and extracts user information.
// On successful validation, it sets X-User-ID and X-Username headers for use by handlers.
// Returns 401 Unauthorized if token is missing, invalid, or expired.
func JWTMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tokenString, err := ExtractTokenFromHeader(r)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(JSONResponse{
				Status:  "error",
				Message: "Authorization required",
			})
			return
		}

		claims, err := ValidateToken(tokenString)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(JSONResponse{
				Status:  "error",
				Message: "Invalid or expired token",
			})
			return
		}

		// Add user info to request context
		r.Header.Set("X-User-ID", claims.UserID)
		r.Header.Set("X-Username", claims.Username)

		next.ServeHTTP(w, r)
	}
}
