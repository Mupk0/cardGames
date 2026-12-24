// Package auth provides caching for user lookups to reduce database queries.
package auth

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"
)

// cachedUserEntry represents a cached user with expiration time.
type cachedUserEntry struct {
	user      *User
	expiresAt time.Time
}

// cachedUserIDEntry represents a cached player ID to user ID mapping with expiration time.
type cachedUserIDEntry struct {
	userID    string
	expiresAt time.Time
}

// cachedSessionEntry represents the current auth_session_id of a user with expiration time.
type cachedSessionEntry struct {
	sessionID int64
	expiresAt time.Time
}

// userCache provides thread-safe caching for user lookups with TTL.
type userCache struct {
	mu              sync.RWMutex
	usersByID       map[string]*cachedUserEntry
	usersByUsername map[string]*cachedUserEntry
	playerToUserID  map[string]*cachedUserIDEntry
	sessions        map[string]cachedSessionEntry
	defaultTTL      time.Duration
	cleanupInterval time.Duration
	stopCleanup     chan struct{}
}

// getDBConnection extracts and validates a *sql.DB from the interface{} parameter.
func getDBConnection(dbConn interface{}) (*sql.DB, error) {
	db, ok := dbConn.(*sql.DB)
	if !ok {
		return nil, fmt.Errorf("invalid database connection type: expected *sql.DB")
	}
	return db, nil
}

// isExpired checks if a cache entry has expired.
func isExpired(expiresAt time.Time) bool {
	return time.Now().After(expiresAt)
}

var (
	// Default cache TTL: 5 minutes
	defaultCacheTTL = 5 * time.Minute
	// Cleanup interval: 1 minute
	defaultCleanupInterval = 1 * time.Minute
	// Global user cache instance
	globalUserCache *userCache
	cacheOnce       sync.Once
)

// initUserCache initializes the global user cache.
func initUserCache() {
	globalUserCache = &userCache{
		usersByID:       make(map[string]*cachedUserEntry),
		usersByUsername: make(map[string]*cachedUserEntry),
		playerToUserID:  make(map[string]*cachedUserIDEntry),
		sessions:        make(map[string]cachedSessionEntry),
		defaultTTL:      defaultCacheTTL,
		cleanupInterval: defaultCleanupInterval,
		stopCleanup:     make(chan struct{}),
	}
	// Start cleanup goroutine
	go globalUserCache.cleanupExpired()
}

// getCache returns the global user cache instance, initializing it if necessary.
func getCache() *userCache {
	cacheOnce.Do(initUserCache)
	return globalUserCache
}

// getUserByIDFromCache retrieves a user from the cache by ID.
// Returns the user and true if found and not expired, nil and false otherwise.
func (c *userCache) getUserByIDFromCache(userID string) (*User, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, exists := c.usersByID[userID]
	if !exists || isExpired(entry.expiresAt) {
		return nil, false
	}

	// Return a copy to avoid mutation
	userCopy := *entry.user
	return &userCopy, true
}

// setUserInCache stores a user in the cache by both ID and username.
func (c *userCache) setUserInCache(user *User) {
	now := time.Now()
	expiresAt := now.Add(c.defaultTTL)

	c.mu.Lock()
	defer c.mu.Unlock()

	userCopy := *user // the caller keeps the original and may change it
	entry := &cachedUserEntry{
		user:      &userCopy,
		expiresAt: expiresAt,
	}
	c.usersByID[user.ID] = entry
	c.usersByUsername[user.Username] = entry
}

// GetUserByIDCached retrieves a user by ID from cache or database.
// If the user is not in cache or expired, it queries the database and caches the result.
func GetUserByIDCached(ctx context.Context, dbConn interface{}, userID string) (*User, error) {
	cache := getCache()

	// Try cache first
	if user, found := cache.getUserByIDFromCache(userID); found {
		return user, nil
	}

	// Cache miss or expired - query database
	db, err := getDBConnection(dbConn)
	if err != nil {
		return nil, fmt.Errorf("get user by ID cached: %w", err)
	}

	user, err := GetUserByID(ctx, db, userID)
	if err != nil {
		return nil, fmt.Errorf("get user by ID cached (userID=%s): %w", userID, err)
	}

	// Cache the result
	cache.setUserInCache(user)
	return user, nil
}

// getUserByUsernameFromCache retrieves a user from the cache by username.
// Returns the user and true if found and not expired, nil and false otherwise.
func (c *userCache) getUserByUsernameFromCache(username string) (*User, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, exists := c.usersByUsername[username]
	if !exists || isExpired(entry.expiresAt) {
		return nil, false
	}

	// Return a copy to avoid mutation
	userCopy := *entry.user
	return &userCopy, true
}

// GetUserByUsernameCached retrieves a user by username from cache or database.
// If the user is not in cache or expired, it queries the database and caches the result.
func GetUserByUsernameCached(ctx context.Context, dbConn interface{}, username string) (*User, error) {
	cache := getCache()

	// Try cache first
	if user, found := cache.getUserByUsernameFromCache(username); found {
		return user, nil
	}

	// Cache miss or expired - query database
	db, err := getDBConnection(dbConn)
	if err != nil {
		return nil, fmt.Errorf("get user by username cached: %w", err)
	}

	user, err := GetUserByUsername(ctx, db, username)
	if err != nil {
		return nil, fmt.Errorf("get user by username cached (username=%s): %w", username, err)
	}

	// Cache the result (by both ID and username)
	cache.setUserInCache(user)
	return user, nil
}

// getUserIDFromPlayerIDCache retrieves a user ID from the cache by player ID.
// Returns the user ID and true if found and not expired, empty string and false otherwise.
func (c *userCache) getUserIDFromPlayerIDCache(playerID string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, exists := c.playerToUserID[playerID]
	if !exists || isExpired(entry.expiresAt) {
		return "", false
	}

	return entry.userID, true
}

// setPlayerToUserIDInCache stores a player ID to user ID mapping in the cache.
func (c *userCache) setPlayerToUserIDInCache(playerID, userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.playerToUserID[playerID] = &cachedUserIDEntry{
		userID:    userID,
		expiresAt: time.Now().Add(c.defaultTTL),
	}
}

// GetUserIDFromPlayerIDCached retrieves the user ID for a player ID from cache or database.
// If the mapping is not in cache or expired, it queries the database and caches the result.
func GetUserIDFromPlayerIDCached(ctx context.Context, dbConn interface{}, playerID string) (string, error) {
	cache := getCache()

	// Try cache first
	if userID, found := cache.getUserIDFromPlayerIDCache(playerID); found {
		return userID, nil
	}

	// Cache miss or expired - query database
	db, err := getDBConnection(dbConn)
	if err != nil {
		return "", fmt.Errorf("get user ID from player ID cached: %w", err)
	}

	userID, err := GetUserIDFromPlayerID(ctx, db, playerID)
	if err != nil {
		return "", fmt.Errorf("get user ID from player ID cached (playerID=%s): %w", playerID, err)
	}

	// Cache the result
	cache.setPlayerToUserIDInCache(playerID, userID)
	return userID, nil
}

// removeUserFromCache removes a user from all cache maps by ID.
func (c *userCache) removeUserFromCache(userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if entry, exists := c.usersByID[userID]; exists {
		delete(c.usersByID, userID)
		// Also remove from username cache if it exists
		if entry.user != nil {
			delete(c.usersByUsername, entry.user.Username)
		}
	}
}

// InvalidateUserCache removes a user from the cache by ID.
// This should be called when user data is updated (e.g., wins/losses).
func InvalidateUserCache(userID string) {
	cache := getCache()
	cache.removeUserFromCache(userID)
}

func (c *userCache) getSession(userID string) (int64, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	entry, exists := c.sessions[userID]
	if !exists || isExpired(entry.expiresAt) {
		return 0, false
	}
	return entry.sessionID, true
}

// setSession stores the session id. Ids only grow, so a smaller one was read before a newer login and
// must not replace it.
func (c *userCache) setSession(userID string, sessionID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if sessionID < c.sessions[userID].sessionID {
		return
	}
	c.sessions[userID] = cachedSessionEntry{sessionID: sessionID, expiresAt: time.Now().Add(sessionCacheTTL)}
}

func (c *userCache) removeSession(userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sessions, userID)
}

// cleanupExpiredEntries removes all expired entries from the cache maps.
func (c *userCache) cleanupExpiredEntries() {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Clean up expired users by ID
	for id, entry := range c.usersByID {
		if isExpired(entry.expiresAt) {
			delete(c.usersByID, id)
		}
	}

	// Clean up expired users by username
	for username, entry := range c.usersByUsername {
		if isExpired(entry.expiresAt) {
			delete(c.usersByUsername, username)
		}
	}

	// Clean up expired player to user ID mappings
	for playerID, entry := range c.playerToUserID {
		if isExpired(entry.expiresAt) {
			delete(c.playerToUserID, playerID)
		}
	}

	for userID, entry := range c.sessions {
		if isExpired(entry.expiresAt) {
			delete(c.sessions, userID)
		}
	}
}

// cleanupExpired periodically removes expired entries from the cache.
func (c *userCache) cleanupExpired() {
	ticker := time.NewTicker(c.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.cleanupExpiredEntries()
		case <-c.stopCleanup:
			return
		}
	}
}
