package db

import "testing"

func TestLobbyListCacheIgnoresStaleList(t *testing.T) {
	t.Cleanup(invalidateLobbyListCache)

	version := lobbyListCacheVersion()
	invalidateLobbyListCache() // the lobby changed while the list was being read
	storeLobbyListCache([]LobbyEntry{{PlayerID: "old"}}, version)
	if _, ok := lobbyListCachedCopy(); ok {
		t.Fatal("a list read before the change must not be cached")
	}

	storeLobbyListCache([]LobbyEntry{{PlayerID: "new"}}, lobbyListCacheVersion())
	if got, ok := lobbyListCachedCopy(); !ok || len(got) != 1 || got[0].PlayerID != "new" {
		t.Fatalf("cached = %v, %v", got, ok)
	}
}
