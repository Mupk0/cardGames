package util

import (
	"strconv"
	"testing"
	"testing/synctest"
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

func TestRateLimiterForgetsTheQuietestClient(t *testing.T) {
	rl := NewRateLimiter(1, time.Hour)
	rl.Allow("first")
	for i := range maxRateLimiterKeys - 1 {
		rl.Allow(strconv.Itoa(i))
	}
	if rl.Allow("first") {
		t.Fatal("a client was forgotten although there is enough space")
	}
	if !rl.Allow("new") {
		t.Error("a new client is refused because of the others")
	}
	if rl.Allow("new") || rl.Allow("0") {
		t.Error("recent clients must still be limited")
	}
	if !rl.Allow("first") {
		t.Error("the quietest client must have been forgotten")
	}
	if n := len(rl.byKey); n != maxRateLimiterKeys || rl.recent.Len() != n {
		t.Errorf("%d clients in the map, %d in the list, want %d", n, rl.recent.Len(), maxRateLimiterKeys)
	}
}

func TestRateLimiterWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rl := NewRateLimiter(2, time.Minute)
		allow := func(key string, want bool) {
			t.Helper()
			if got := rl.Allow(key); got != want {
				t.Errorf("%s allowed = %v, want %v", key, got, want)
			}
		}
		allow("a", true)
		time.Sleep(40 * time.Second)
		allow("a", true)
		allow("b", true)
		allow("a", false)
		time.Sleep(20 * time.Second) // the first request has left the window, the second one has not
		allow("a", true)
		allow("a", false)
		time.Sleep(time.Minute)
		allow("c", true)
		if len(rl.byKey) != 1 || rl.recent.Len() != 1 {
			t.Errorf("%d clients are remembered, want only the active one", len(rl.byKey))
		}
	})
}
