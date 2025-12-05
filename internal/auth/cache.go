// Package auth provides caching for user lookups to reduce database queries.
package auth

import (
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

// userCache provides thread-safe caching for user lookups with TTL.
type userCache struct {
	mu              sync.RWMutex
	usersByID       map[string]*cachedUserEntry
	usersByUsername map[string]*cachedUserEntry
	playerToUserID  map[string]*cachedUserIDEntry
	defaultTTL      time.Duration
	cleanupInterval time.Duration
	stopCleanup     chan struct{}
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

// GetUserByIDCached retrieves a user by ID from cache or database.
// If the user is not in cache or expired, it queries the database and caches the result.
func GetUserByIDCached(dbConn interface{}, userID string) (*User, error) {
	cache := getCache()

	// Try cache first
	cache.mu.RLock()
	if entry, exists := cache.usersByID[userID]; exists {
		if time.Now().Before(entry.expiresAt) {
			// Cache hit - return cached user (create a copy to avoid mutation)
			user := *entry.user
			cache.mu.RUnlock()
			return &user, nil
		}
		// Entry expired, will be removed by cleanup
	}
	cache.mu.RUnlock()

	// Cache miss or expired - query database
	// Type assertion for dbConn
	db, ok := dbConn.(*sql.DB)
	if !ok {
		return nil, fmt.Errorf("invalid database connection type")
	}
	user, err := GetUserByID(db, userID)
	if err != nil {
		return nil, err
	}

	// Cache the result
	cache.mu.Lock()
	cache.usersByID[userID] = &cachedUserEntry{
		user:      user,
		expiresAt: time.Now().Add(cache.defaultTTL),
	}
	cache.mu.Unlock()

	return user, nil
}

// GetUserByUsernameCached retrieves a user by username from cache or database.
// If the user is not in cache or expired, it queries the database and caches the result.
func GetUserByUsernameCached(dbConn interface{}, username string) (*User, error) {
	cache := getCache()

	// Try cache first
	cache.mu.RLock()
	if entry, exists := cache.usersByUsername[username]; exists {
		if time.Now().Before(entry.expiresAt) {
			// Cache hit - return cached user (create a copy to avoid mutation)
			user := *entry.user
			cache.mu.RUnlock()
			return &user, nil
		}
		// Entry expired, will be removed by cleanup
	}
	cache.mu.RUnlock()

	// Cache miss or expired - query database
	// Type assertion for dbConn
	db, ok := dbConn.(*sql.DB)
	if !ok {
		return nil, fmt.Errorf("invalid database connection type")
	}
	user, err := GetUserByUsername(db, username)
	if err != nil {
		return nil, err
	}

	// Cache the result (by both ID and username)
	cache.mu.Lock()
	cache.usersByUsername[username] = &cachedUserEntry{
		user:      user,
		expiresAt: time.Now().Add(cache.defaultTTL),
	}
	// Also cache by ID for faster lookups
	cache.usersByID[user.ID] = &cachedUserEntry{
		user:      user,
		expiresAt: time.Now().Add(cache.defaultTTL),
	}
	cache.mu.Unlock()

	return user, nil
}

// GetUserIDFromPlayerIDCached retrieves the user ID for a player ID from cache or database.
// If the mapping is not in cache or expired, it queries the database and caches the result.
func GetUserIDFromPlayerIDCached(dbConn interface{}, playerID string) (string, error) {
	cache := getCache()

	// Try cache first
	cache.mu.RLock()
	if entry, exists := cache.playerToUserID[playerID]; exists {
		if time.Now().Before(entry.expiresAt) {
			// Cache hit
			userID := entry.userID
			cache.mu.RUnlock()
			return userID, nil
		}
		// Entry expired, will be removed by cleanup
	}
	cache.mu.RUnlock()

	// Cache miss or expired - query database
	// Type assertion for dbConn
	db, ok := dbConn.(*sql.DB)
	if !ok {
		return "", fmt.Errorf("invalid database connection type")
	}
	userID, err := GetUserIDFromPlayerID(db, playerID)
	if err != nil {
		return "", err
	}

	// Cache the result
	cache.mu.Lock()
	cache.playerToUserID[playerID] = &cachedUserIDEntry{
		userID:    userID,
		expiresAt: time.Now().Add(cache.defaultTTL),
	}
	cache.mu.Unlock()

	return userID, nil
}

// InvalidateUserCache removes a user from the cache by ID.
// This should be called when user data is updated (e.g., wins/losses).
func InvalidateUserCache(userID string) {
	cache := getCache()
	cache.mu.Lock()
	defer cache.mu.Unlock()

	// Remove from both caches
	if entry, exists := cache.usersByID[userID]; exists {
		delete(cache.usersByID, userID)
		// Also remove from username cache if it exists
		if entry.user != nil {
			delete(cache.usersByUsername, entry.user.Username)
		}
	}
}

// InvalidateUserCacheByUsername removes a user from the cache by username.
func InvalidateUserCacheByUsername(username string) {
	cache := getCache()
	cache.mu.Lock()
	defer cache.mu.Unlock()

	if entry, exists := cache.usersByUsername[username]; exists {
		delete(cache.usersByUsername, username)
		// Also remove from ID cache if it exists
		if entry.user != nil {
			delete(cache.usersByID, entry.user.ID)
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
			c.mu.Lock()
			now := time.Now()

			// Clean up expired users by ID
			for id, entry := range c.usersByID {
				if now.After(entry.expiresAt) {
					delete(c.usersByID, id)
				}
			}

			// Clean up expired users by username
			for username, entry := range c.usersByUsername {
				if now.After(entry.expiresAt) {
					delete(c.usersByUsername, username)
				}
			}

			// Clean up expired player to user ID mappings
			for playerID, entry := range c.playerToUserID {
				if now.After(entry.expiresAt) {
					delete(c.playerToUserID, playerID)
				}
			}

			c.mu.Unlock()
		case <-c.stopCleanup:
			return
		}
	}
}

// GetCacheStats returns statistics about the cache (for monitoring/debugging).
func GetCacheStats() map[string]interface{} {
	cache := getCache()
	cache.mu.RLock()
	defer cache.mu.RUnlock()

	return map[string]interface{}{
		"users_by_id_count":       len(cache.usersByID),
		"users_by_username_count": len(cache.usersByUsername),
		"player_to_userid_count":  len(cache.playerToUserID),
		"default_ttl_seconds":     cache.defaultTTL.Seconds(),
	}
}

