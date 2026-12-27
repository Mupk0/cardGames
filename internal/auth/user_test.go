package auth

import "testing"

func TestHashPasswordCheckPassword(t *testing.T) {
	hash, err := HashPassword("my-password-1")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPasswordHash("my-password-1", hash) {
		t.Fatal("expected match")
	}
	if CheckPasswordHash("wrong", hash) {
		t.Fatal("expected mismatch")
	}
}
