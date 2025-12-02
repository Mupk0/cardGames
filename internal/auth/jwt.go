// Package auth provides JWT token generation and validation for user authentication.
package auth

import (
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// DefaultJWTSecret is the default secret key used in development (should be changed in production)
	DefaultJWTSecret = "your-secret-key-change-in-production"
	// TokenExpiration is how long JWT tokens remain valid (24 hours)
	TokenExpiration = 24 * time.Hour
)

var jwtSecret []byte

func init() {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = DefaultJWTSecret
	}
	jwtSecret = []byte(secret)
}

// Claims represents the JWT token claims containing user information.
type Claims struct {
	UserID   string `json:"user_id"`  // User's unique identifier
	Username string `json:"username"` // User's username
	jwt.RegisteredClaims
}

// GenerateToken creates a new JWT token for a user with the provided userID and username.
// The token expires after TokenExpiration (24 hours).
// Returns the signed token string or an error if signing fails.
func GenerateToken(userID, username string) (string, error) {
	expirationTime := time.Now().Add(TokenExpiration)

	claims := &Claims{
		UserID:   userID,
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jwtSecret)
	if err != nil {
		return "", err
	}

	return tokenString, nil
}

// ValidateToken validates a JWT token string and extracts the claims.
// Returns the claims if the token is valid, or an error if validation fails.
func ValidateToken(tokenString string) (*Claims, error) {
	claims := &Claims{}

	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return jwtSecret, nil
	})

	if err != nil {
		return nil, err
	}

	if !token.Valid {
		return nil, errors.New("invalid token")
	}

	return claims, nil
}

// ExtractTokenFromHeader extracts the JWT token from the Authorization header.
// Supports both "Bearer <token>" format and plain token format.
// Returns the token string or an error if the header is missing.
func ExtractTokenFromHeader(r *http.Request) (string, error) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return "", errors.New("authorization header missing")
	}

	// Check if it starts with "Bearer "
	if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
		return authHeader[7:], nil
	}

	return authHeader, nil
}
