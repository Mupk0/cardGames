// Package util provides rate limiting utilities.
package util

import (
	"container/list"
	"sync"
	"time"
)

// maxRateLimiterKeys caps the number of tracked clients to prevent unbounded memory growth.
const maxRateLimiterKeys = 10_000

// RateLimiter provides simple in-memory rate limiting.
type RateLimiter struct {
	mu     sync.Mutex
	byKey  map[string]*list.Element
	recent *list.List    // of *rateEntry, the latest allowed request first
	limit  int           // Maximum number of requests
	window time.Duration // Time window for rate limiting
}

type rateEntry struct {
	key      string
	requests []time.Time // allowed ones, never empty; the oldest first
}

// NewRateLimiter creates a new rate limiter with the specified limit and time window.
// Example: NewRateLimiter(5, time.Minute) allows 5 requests per minute per key.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{byKey: make(map[string]*list.Element), recent: list.New(), limit: limit, window: window}
}

// Allow checks if a request from the given key should be allowed.
// Returns true if the request is allowed, false if rate limit is exceeded.
func (rl *RateLimiter) Allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-rl.window)
	rl.removeExpired(cutoff)

	el := rl.byKey[key]
	if el == nil {
		// When there are too many clients, forget the one that has been quiet for longest. Refusing new
		// clients instead would let anybody with enough addresses lock everyone else out.
		if len(rl.byKey) >= maxRateLimiterKeys {
			rl.remove(rl.recent.Back())
		}
		el = rl.recent.PushFront(&rateEntry{key: key})
		rl.byKey[key] = el
	}

	entry := el.Value.(*rateEntry)
	for len(entry.requests) > 0 && !entry.requests[0].After(cutoff) {
		entry.requests = entry.requests[1:]
	}
	if len(entry.requests) >= rl.limit {
		return false
	}
	entry.requests = append(entry.requests, now)
	rl.recent.MoveToFront(el)
	return true
}

// removeExpired forgets clients without requests in the window. They are at the end of the list.
func (rl *RateLimiter) removeExpired(cutoff time.Time) {
	for el := rl.recent.Back(); el != nil; el = rl.recent.Back() {
		requests := el.Value.(*rateEntry).requests
		if len(requests) > 0 && requests[len(requests)-1].After(cutoff) {
			return
		}
		rl.remove(el)
	}
}

func (rl *RateLimiter) remove(el *list.Element) {
	delete(rl.byKey, el.Value.(*rateEntry).key)
	rl.recent.Remove(el)
}
