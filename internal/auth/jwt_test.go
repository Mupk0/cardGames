package auth

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestMain(m *testing.M) {
	InitJWT(JWTOptions{
		CurrentSecret:  strings.Repeat("c", 32),
		PreviousSecret: strings.Repeat("p", 32),
		AccessTokenTTL: time.Hour,
		CurrentKeyID:   "current",
		PreviousKeyID:  "previous",
	})
	os.Exit(m.Run())
}

func TestGenerateTokenValidateToken(t *testing.T) {
	tok, err := GenerateToken("user-1", "alice", 42)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ValidateToken(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != "user-1" || claims.Username != "alice" || claims.AuthSessionID != 42 {
		t.Fatalf("%+v", claims)
	}
}

func TestValidateToken_signedWithPreviousSecret(t *testing.T) {
	claims := &Claims{
		UserID:        "u",
		Username:      "n",
		AuthSessionID: 1,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token.Header["kid"] = "previous"
	signed, err := token.SignedString(jwtPreviousSecret)
	if err != nil {
		t.Fatal(err)
	}
	out, err := ValidateToken(signed)
	if err != nil {
		t.Fatal(err)
	}
	if out.UserID != "u" {
		t.Fatal(out.UserID)
	}
}

func TestValidateToken_unknownKid(t *testing.T) {
	claims := &Claims{
		UserID: "u", Username: "n", AuthSessionID: 1,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token.Header["kid"] = "other"
	signed, err := token.SignedString(jwtCurrentSecret)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ValidateToken(signed)
	if err == nil {
		t.Fatal("want error")
	}
}
