package db

import (
	"slices"
	"sync"
)

// lobbyCache keeps the lobby list between changes. The zero value is an empty cache.
type lobbyCache struct {
	mu      sync.RWMutex
	valid   bool
	version uint64 // incremented on every invalidation
	entries []LobbyEntry
}

func (c *lobbyCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.valid = false
	c.version++
	c.entries = nil
}

// get returns a copy of the cached list.
func (c *lobbyCache) get() ([]LobbyEntry, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return slices.Clone(c.entries), c.valid
}

func (c *lobbyCache) currentVersion() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.version
}

// store caches entries unless the lobby has changed since version was read: a stale list would hide
// waiting players from matchmaking until the next lobby change.
func (c *lobbyCache) store(entries []LobbyEntry, version uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.version != version {
		return
	}
	c.entries = slices.Clone(entries)
	c.valid = true
}
