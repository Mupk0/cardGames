// Package auth provides JWT token generation and validation for user authentication.
package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// TokenExpiration is how long JWT tokens remain valid (24 hours)
	TokenExpiration = 24 * time.Hour
)

var jwtSecret []byte

// InitJWT initializes the JWT secret from the provided secret string.
// This should be called during application startup with the secret from config.
func InitJWT(secret string) {
	if secret == "" {
		panic("JWT secret cannot be empty")
	}
	if len(secret) < 32 {
		panic(fmt.Sprintf("JWT secret must be at least 32 characters (got %d)", len(secret)))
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
		return "", fmt.Errorf("generate token: sign token (userID=%s, username=%s): %w", userID, username, err)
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

	if !token.Valid {
		return claims, fmt.Errorf("validate token: token is not valid")
	}
	if err != nil {
		return nil, fmt.Errorf("validate token: parse token: %w", err)
	}

	return claims, nil
}
