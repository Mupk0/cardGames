//go:build integration

package db

import (
	"testing"

	"github.com/google/uuid"
)

func TestLobbyKeepsKindOfSearch(t *testing.T) {
	ctx := t.Context()
	id := uuid.NewString()
	if _, err := testDB.conn.Exec(`INSERT INTO users (id, username, password_hash) VALUES ($1, $2, 'x')`, id, "kind_"+id[:8]); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = testDB.conn.Exec(`DELETE FROM users WHERE id = $1`, id) })
	search := func(kind string) LobbyEntry {
		t.Helper()
		if err := testDB.LobbyUpsert(ctx, id, true, kind); err != nil {
			t.Fatal(err)
		}
		entries, err := testDB.LobbyList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.PlayerID == id {
				if e.Kind != kind || !e.Ready {
					t.Errorf("entry = %+v, want the kind %q", e, kind)
				}
				return e
			}
		}
		t.Fatal("not in the lobby")
		return LobbyEntry{}
	}
	first := search("durak")
	if again := search("durak"); !again.SearchStartedAt.Equal(first.SearchStartedAt) {
		t.Error("a repeated request has started the search again")
	}
	if other := search("other"); !other.SearchStartedAt.After(first.SearchStartedAt) {
		t.Error("the time of the search for another game counts")
	}
}
