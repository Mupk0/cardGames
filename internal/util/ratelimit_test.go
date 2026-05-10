package util

import (
	"testing"
	"time"
)

func TestRateLimiter_AllowWithinLimit(t *testing.T) {
	rl := NewRateLimiter(3, time.Hour)
	for i := 0; i < 3; i++ {
		if !rl.Allow("k") {
			t.Fatalf("request %d should be allowed", i)
		}
	}
	if rl.Allow("k") {
		t.Fatal("fourth request should be denied")
	}
}

func TestRateLimiter_separateKeys(t *testing.T) {
	rl := NewRateLimiter(1, time.Hour)
	if !rl.Allow("a") {
		t.Fatal("a1")
	}
	if !rl.Allow("b") {
		t.Fatal("b1")
	}
	if rl.Allow("a") {
		t.Fatal("a2 should deny")
	}
}
