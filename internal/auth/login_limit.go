package auth

import (
	"strings"
	"sync"
	"time"

	"github.com/Mupk0/cardGames/internal/util"
)

const (
	// Logins to one account from addresses where it has not been used, all of them together.
	loginAttempts = 10
	loginWindow   = 15 * time.Minute
	// knownAddressTTL is how long an address is known after the account was used there.
	knownAddressTTL = 30 * 24 * time.Hour
	// maxKnownAddresses limits the memory; above it a random one is forgotten.
	maxKnownAddresses = 100_000
)

// loginLimiter slows down guessing the password of one account from many addresses. The addresses where the
// account has been used are not limited, so that nobody can lock its owner out by failing to sign in. The limit
// per address applies to them as well, see cmd/server.
type loginLimiter struct {
	attempts *util.RateLimiter

	mu    sync.Mutex
	known map[knownAddress]time.Time // until when
}

type knownAddress struct{ username, limitKey string }

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: util.NewRateLimiter(loginAttempts, loginWindow), known: make(map[knownAddress]time.Time)}
}

// allow counts an attempt before the password is checked, otherwise simultaneous ones would not be limited. It
// does not depend on whether there is such an account.
func (l *loginLimiter) allow(username, ip string) bool {
	username = strings.TrimSpace(username)
	if len(username) > util.MaxUsernameLength {
		return true // there is no such account, and long keys would take memory
	}
	l.mu.Lock()
	until := l.known[knownAddress{username, util.LimitKey(ip)}]
	l.mu.Unlock()
	return time.Now().Before(until) || l.attempts.Allow(username)
}

// remember notes that the owner of the account uses it from this address.
func (l *loginLimiter) remember(username, ip string) {
	key := knownAddress{username, util.LimitKey(ip)}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, found := l.known[key]; !found && len(l.known) >= maxKnownAddresses {
		for other := range l.known { // the order of a map is random
			delete(l.known, other)
			break
		}
	}
	l.known[key] = time.Now().Add(knownAddressTTL)
}
