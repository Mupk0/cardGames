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

// JWTService issues and checks access tokens.
type JWTService struct {
	currentSecret  []byte
	previousSecret []byte // nil if there is no rotation in progress
	accessTokenTTL time.Duration
	currentKID     string
	previousKID    string
}

// NewJWTService checks the options. kid headers identify the signing key for rotation.
func NewJWTService(opts JWTOptions) (*JWTService, error) {
	if opts.CurrentSecret == "" {
		return nil, errors.New("JWT current secret cannot be empty")
	}
	if len(opts.CurrentSecret) < 32 {
		return nil, fmt.Errorf("JWT secret must be at least 32 characters (got %d)", len(opts.CurrentSecret))
	}
	s := &JWTService{
		currentSecret:  []byte(opts.CurrentSecret),
		accessTokenTTL: opts.AccessTokenTTL,
		currentKID:     opts.CurrentKeyID,
		previousKID:    opts.PreviousKeyID,
	}
	if opts.PreviousSecret != "" {
		if len(opts.PreviousSecret) < 32 {
			return nil, fmt.Errorf("JWT previous secret must be at least 32 characters (got %d)", len(opts.PreviousSecret))
		}
		s.previousSecret = []byte(opts.PreviousSecret)
	}
	if s.accessTokenTTL <= 0 {
		s.accessTokenTTL = 15 * time.Minute
	}
	if s.currentKID == "" {
		s.currentKID = "current"
	}
	if s.previousKID == "" {
		s.previousKID = "previous"
	}
	return s, nil
}

// Claims represents the JWT access token claims.
type Claims struct {
	UserID        string `json:"user_id"`
	Username      string `json:"username"`
	AuthSessionID int64  `json:"auth_sid"`
	jwt.RegisteredClaims
}

// GenerateToken creates a short-lived access JWT with kid header (current key).
// authSessionID must match users.auth_session_id for the token to be accepted.
func (s *JWTService) GenerateToken(userID, username string, authSessionID int64) (string, error) {
	expirationTime := time.Now().Add(s.accessTokenTTL)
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
	token.Header["kid"] = s.currentKID
	tokenString, err := token.SignedString(s.currentSecret)
	if err != nil {
		return "", fmt.Errorf("generate token: sign (userID=%s): %w", userID, err)
	}
	return tokenString, nil
}

func (s *JWTService) keyFunc(token *jwt.Token) (interface{}, error) {
	if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
		return nil, errors.New("unexpected signing method")
	}
	kid, _ := token.Header["kid"].(string)
	switch kid {
	case s.currentKID:
		return s.currentSecret, nil
	case s.previousKID:
		if len(s.previousSecret) == 0 {
			return nil, errors.New("previous signing key not configured")
		}
		return s.previousSecret, nil
	case "":
		// Tokens without kid: prefer current (legacy issuers)
		return s.currentSecret, nil
	default:
		return nil, fmt.Errorf("unknown kid %q", kid)
	}
}

// ValidateToken validates an access JWT and returns claims.
func (s *JWTService) ValidateToken(tokenString string) (*Claims, error) {
	claims := &Claims{}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{"HS256"}))
	token, err := parser.ParseWithClaims(tokenString, claims, s.keyFunc)
	if err == nil && token.Valid {
		return claims, nil
	}
	// Secret rotation overlap: kid still "current" but signature used former secret (now JWT_SECRET_PREVIOUS)
	if len(s.previousSecret) > 0 {
		t, _, _ := jwt.NewParser().ParseUnverified(tokenString, &Claims{})
		if t != nil {
			kid, _ := t.Header["kid"].(string)
			if kid == s.currentKID || kid == "" {
				if c2, err2 := s.parseWithSecret(tokenString, s.previousSecret); err2 == nil {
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

func (s *JWTService) parseWithSecret(tokenString string, secret []byte) (*Claims, error) {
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
	if kid != "" && kid != s.currentKID && kid != s.previousKID {
		return nil, fmt.Errorf("unknown kid %q", kid)
	}
	return claims, nil
}
