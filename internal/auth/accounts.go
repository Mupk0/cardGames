package auth

import (
	"context"
	"database/sql"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/telemetry"
)

const (
	userCacheTTL         = 5 * time.Minute
	cacheCleanupInterval = time.Minute
	tokenCleanupInterval = time.Hour
	defaultRefreshTTL    = 168 * time.Hour
)

// Accounts stores users, their sessions and refresh tokens. Frequently needed data is cached.
type Accounts struct {
	db         *db.DB
	conn       *sql.DB
	refreshTTL time.Duration
	cache      *userCache
}

// NewAccounts returns accounts stored in database. New refresh tokens are valid for refreshTTL, 0 = 7 days.
func NewAccounts(database *db.DB, refreshTTL time.Duration) *Accounts {
	if refreshTTL <= 0 {
		refreshTTL = defaultRefreshTTL
	}
	return &Accounts{db: database, conn: database.Conn(), refreshTTL: refreshTTL, cache: newUserCache(userCacheTTL)}
}

// StartCleanup removes expired cache entries, refresh tokens, password resets and lost guests periodically until ctx is cancelled.
// Tokens are cleaned at once too: those of users who never come back would stay in the table forever.
func (a *Accounts) StartCleanup(ctx context.Context) {
	go every(ctx, cacheCleanupInterval, a.cache.cleanupExpiredEntries)
	cleanupTokens := func() {
		a.cleanupExpiredRefreshTokens(ctx)
		a.cleanupExpiredPasswordResets(ctx)
		a.cleanupLostGuests(ctx) // after the tokens that would lead back to them
	}
	go func() {
		telemetry.Protect(ctx, "account cleanup", cleanupTokens)
		every(ctx, tokenCleanupInterval, cleanupTokens)
	}()
}

func every(ctx context.Context, interval time.Duration, fn func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			telemetry.Protect(ctx, "account cleanup", fn)
		}
	}
}
