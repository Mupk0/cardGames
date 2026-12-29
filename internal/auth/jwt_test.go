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

// The server signs every token with the key ID "current", so after a change of the key the old tokens have it too.
func TestTokensOutliveChangeOfKey(t *testing.T) {
	oldSecret, newSecret := strings.Repeat("o", 32), strings.Repeat("n", 32)
	service := func(current, previous string, ttl time.Duration) *JWTService {
		t.Helper()
		s, err := NewJWTService(JWTOptions{CurrentSecret: current, PreviousSecret: previous, AccessTokenTTL: ttl})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	issue := func(s *JWTService) string {
		t.Helper()
		token, err := s.GenerateToken("user-1", "alice", 42)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	old, changed := issue(service(oldSecret, "", time.Hour)), service(newSecret, oldSecret, time.Hour)
	for name, token := range map[string]string{"old": old, "new": issue(changed)} {
		claims, err := changed.ValidateToken(token)
		if err != nil {
			t.Errorf("%s token: %v", name, err)
		} else if claims.UserID != "user-1" || claims.Username != "alice" || claims.AuthSessionID != 42 {
			t.Errorf("%s token: claims = %+v", name, claims)
		}
	}

	if _, err := service(newSecret, "", time.Hour).ValidateToken(old); err == nil {
		t.Error("the old token is accepted without the previous key")
	}
	if _, err := service(newSecret, strings.Repeat("x", 32), time.Hour).ValidateToken(old); err == nil {
		t.Error("the old token is accepted with another previous key")
	}
	if _, err := changed.ValidateToken(issue(service(oldSecret, "", time.Nanosecond))); err == nil {
		t.Error("an expired token is accepted because it has the previous key")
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
