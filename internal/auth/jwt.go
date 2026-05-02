// Package auth provides JWT access token generation and validation.
package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// JWTOptions configures signing keys and TTL for access tokens.
type JWTOptions struct {
	CurrentSecret  string
	PreviousSecret string
	AccessTokenTTL time.Duration
	CurrentKeyID   string
	PreviousKeyID  string
}

var (
	jwtCurrentSecret  []byte
	jwtPreviousSecret []byte
	accessTokenTTL    time.Duration
	currentKID        string
	previousKID       string
)

// InitJWT initializes HMAC secrets and access token lifetime. kid headers identify the signing key for rotation.
func InitJWT(opts JWTOptions) {
	if opts.CurrentSecret == "" {
		panic("JWT current secret cannot be empty")
	}
	if len(opts.CurrentSecret) < 32 {
		panic(fmt.Sprintf("JWT secret must be at least 32 characters (got %d)", len(opts.CurrentSecret)))
	}
	jwtCurrentSecret = []byte(opts.CurrentSecret)
	if opts.PreviousSecret != "" {
		if len(opts.PreviousSecret) < 32 {
			panic(fmt.Sprintf("JWT previous secret must be at least 32 characters (got %d)", len(opts.PreviousSecret)))
		}
		jwtPreviousSecret = []byte(opts.PreviousSecret)
	} else {
		jwtPreviousSecret = nil
	}
	accessTokenTTL = opts.AccessTokenTTL
	if accessTokenTTL <= 0 {
		accessTokenTTL = 15 * time.Minute
	}
	currentKID = opts.CurrentKeyID
	if currentKID == "" {
		currentKID = "current"
	}
	previousKID = opts.PreviousKeyID
	if previousKID == "" {
		previousKID = "previous"
	}
}

// Claims represents the JWT access token claims.
type Claims struct {
	UserID         string `json:"user_id"`
	Username       string `json:"username"`
	AuthSessionID  int64  `json:"auth_sid"`
	jwt.RegisteredClaims
}

// GenerateToken creates a short-lived access JWT with kid header (current key).
// authSessionID must match users.auth_session_id for the token to be accepted.
func GenerateToken(userID, username string, authSessionID int64) (string, error) {
	expirationTime := time.Now().Add(accessTokenTTL)
	claims := &Claims{
		UserID:        userID,
		Username:      username,
		AuthSessionID: authSessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token.Header["kid"] = currentKID
	tokenString, err := token.SignedString(jwtCurrentSecret)
	if err != nil {
		return "", fmt.Errorf("generate token: sign (userID=%s): %w", userID, err)
	}
	return tokenString, nil
}

func keyFunc(token *jwt.Token) (interface{}, error) {
	if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
		return nil, errors.New("unexpected signing method")
	}
	kid, _ := token.Header["kid"].(string)
	switch kid {
	case currentKID:
		return jwtCurrentSecret, nil
	case previousKID:
		if len(jwtPreviousSecret) == 0 {
			return nil, errors.New("previous signing key not configured")
		}
		return jwtPreviousSecret, nil
	case "":
		// Tokens without kid: prefer current (legacy issuers)
		return jwtCurrentSecret, nil
	default:
		return nil, fmt.Errorf("unknown kid %q", kid)
	}
}

// ValidateToken validates an access JWT and returns claims.
func ValidateToken(tokenString string) (*Claims, error) {
	claims := &Claims{}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{"HS256"}))
	token, err := parser.ParseWithClaims(tokenString, claims, keyFunc)
	if err == nil && token.Valid {
		return claims, nil
	}
	// Secret rotation overlap: kid still "current" but signature used former secret (now JWT_SECRET_PREVIOUS)
	if len(jwtPreviousSecret) > 0 {
		t, _, _ := jwt.NewParser().ParseUnverified(tokenString, &Claims{})
		if t != nil {
			kid, _ := t.Header["kid"].(string)
			if kid == currentKID || kid == "" {
				if c2, err2 := parseWithSecret(tokenString, jwtPreviousSecret); err2 == nil {
					return c2, nil
				}
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("validate token: %w", err)
	}
	return nil, fmt.Errorf("validate token: token is not valid")
}

func parseWithSecret(tokenString string, secret []byte) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return claims, fmt.Errorf("token invalid")
	}
	kid, _ := token.Header["kid"].(string)
	if kid != "" && kid != currentKID && kid != previousKID {
		return nil, fmt.Errorf("unknown kid %q", kid)
	}
	return claims, nil
}
