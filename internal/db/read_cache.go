package db

import "sync"

var lobbyListSnapshot = struct {
	mu      sync.RWMutex
	valid   bool
	version uint64 // incremented on every invalidation
	entries []LobbyEntry
}{}

func invalidateLobbyListCache() {
	lobbyListSnapshot.mu.Lock()
	lobbyListSnapshot.valid = false
	lobbyListSnapshot.version++
	lobbyListSnapshot.entries = nil
	lobbyListSnapshot.mu.Unlock()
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
