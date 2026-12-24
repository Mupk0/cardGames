package db

import "testing"

func TestLobbyCacheIgnoresStaleList(t *testing.T) {
	var c lobbyCache
	version := c.currentVersion()
	c.invalidate() // the lobby changed while the list was being read
	c.store([]LobbyEntry{{PlayerID: "old"}}, version)
	if _, ok := c.get(); ok {
		t.Fatal("a list read before the change must not be cached")
	}

	c.store([]LobbyEntry{{PlayerID: "new"}}, c.currentVersion())
	if got, ok := c.get(); !ok || len(got) != 1 || got[0].PlayerID != "new" {
		t.Fatalf("cached = %v, %v", got, ok)
	}
}
