package db

import (
	"sync"
	"time"
)

// activeGameIDsCacheTTL bounds staleness for the active-game list (turn-timeout poller).
const activeGameIDsCacheTTL = 400 * time.Millisecond

var lobbyListSnapshot = struct {
	mu      sync.RWMutex
	valid   bool
	version uint64 // incremented on every invalidation
	entries []LobbyEntry
}{}

var activeGameIDsCache = struct {
	mu  sync.RWMutex
	ids []string
	at  time.Time
}{}

func invalidateLobbyListCache() {
	lobbyListSnapshot.mu.Lock()
	lobbyListSnapshot.valid = false
	lobbyListSnapshot.version++
	lobbyListSnapshot.entries = nil
	lobbyListSnapshot.mu.Unlock()
}

// InvalidateActiveGameListCache clears the cached active game id list (e.g. after SaveGame).
func InvalidateActiveGameListCache() {
	activeGameIDsCache.mu.Lock()
	activeGameIDsCache.ids = nil
	activeGameIDsCache.at = time.Time{}
	activeGameIDsCache.mu.Unlock()
}

func lobbyListCachedCopy() ([]LobbyEntry, bool) {
	lobbyListSnapshot.mu.RLock()
	defer lobbyListSnapshot.mu.RUnlock()
	if !lobbyListSnapshot.valid || lobbyListSnapshot.entries == nil {
		return nil, false
	}
	out := make([]LobbyEntry, len(lobbyListSnapshot.entries))
	copy(out, lobbyListSnapshot.entries)
	return out, true
}

func lobbyListCacheVersion() uint64 {
	lobbyListSnapshot.mu.RLock()
	defer lobbyListSnapshot.mu.RUnlock()
	return lobbyListSnapshot.version
}

// storeLobbyListCache caches entries unless the lobby has changed since version was read: a stale list
// would hide waiting players from matchmaking until the next lobby change.
func storeLobbyListCache(entries []LobbyEntry, version uint64) {
	lobbyListSnapshot.mu.Lock()
	defer lobbyListSnapshot.mu.Unlock()
	if lobbyListSnapshot.version != version {
		return
	}
	lobbyListSnapshot.entries = make([]LobbyEntry, len(entries))
	copy(lobbyListSnapshot.entries, entries)
	lobbyListSnapshot.valid = true
}

func activeGameIDsCachedCopy() ([]string, bool) {
	activeGameIDsCache.mu.RLock()
	defer activeGameIDsCache.mu.RUnlock()
	if activeGameIDsCache.ids == nil || time.Since(activeGameIDsCache.at) > activeGameIDsCacheTTL {
		return nil, false
	}
	out := make([]string, len(activeGameIDsCache.ids))
	copy(out, activeGameIDsCache.ids)
	return out, true
}

func storeActiveGameIDsCache(ids []string) {
	activeGameIDsCache.mu.Lock()
	defer activeGameIDsCache.mu.Unlock()
	activeGameIDsCache.ids = make([]string, len(ids))
	copy(activeGameIDsCache.ids, ids)
	activeGameIDsCache.at = time.Now()
}
