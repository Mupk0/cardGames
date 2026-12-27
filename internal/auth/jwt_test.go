package auth

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	testJWT *JWTService
)

func TestMain(m *testing.M) {
	bcryptCost = 8 // the production cost makes the tests several times slower, especially with -race
	var err error
	testJWT, err = NewJWTService(JWTOptions{
		CurrentSecret:  strings.Repeat("c", 32),
		PreviousSecret: strings.Repeat("p", 32),
		AccessTokenTTL: time.Hour,
		CurrentKeyID:   "current",
		PreviousKeyID:  "previous",
	})
	if err != nil {
		panic(err)
	}
	setUpDatabase()
	os.Exit(m.Run())
}

func TestGenerateTokenValidateToken(t *testing.T) {
	tok, err := testJWT.GenerateToken("user-1", "alice", 42)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := testJWT.ValidateToken(tok)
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
	signed, err := token.SignedString(testJWT.previousSecret)
	if err != nil {
		t.Fatal(err)
	}
	out, err := testJWT.ValidateToken(signed)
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
	signed, err := token.SignedString(testJWT.currentSecret)
	if err != nil {
		t.Fatal(err)
	}
	_, err = testJWT.ValidateToken(signed)
	if err == nil {
		t.Fatal("want error")
	}
}

func TestNewJWTService_rejectsWeakSecrets(t *testing.T) {
	strong := strings.Repeat("s", 32)
	for name, opts := range map[string]JWTOptions{
		"empty":          {},
		"short":          {CurrentSecret: "short"},
		"short previous": {CurrentSecret: strong, PreviousSecret: "short"},
	} {
		if _, err := NewJWTService(opts); err == nil {
			t.Errorf("%s secret was accepted", name)
		}
	}
}

func TestJWTServicesAreIndependent(t *testing.T) {
	other, err := NewJWTService(JWTOptions{CurrentSecret: strings.Repeat("o", 32)})
	if err != nil {
		t.Fatal(err)
	}
	token, err := other.GenerateToken("u", "n", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testJWT.ValidateToken(token); err == nil {
		t.Error("a token signed by another service was accepted")
	}
	if _, err := other.ValidateToken(token); err != nil {
		t.Errorf("own token: %v", err)
	}
}

// setUpDatabase is replaced in integration tests.
var setUpDatabase = func() {}
