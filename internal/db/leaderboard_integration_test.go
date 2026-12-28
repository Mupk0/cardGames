//go:build integration

package db

import (
	"testing"

	"github.com/google/uuid"
)

func TestLeaderboard(t *testing.T) {
	// Higher than any rating in the database, so other rows do not matter
	const top = 1_000_000
	add := func(name string, rating, wins, losses int) string {
		t.Helper()
		id := uuid.NewString()
		if _, err := testDB.conn.Exec(`INSERT INTO users (id, username, password_hash) VALUES ($1, $2, 'x')`, id, name+"_"+id[:8]); err != nil {
			t.Fatal(err)
		}
		if _, err := testDB.conn.Exec(`INSERT INTO ratings (user_id, kind, rating, wins, losses) VALUES ($1, 'durak', $2, $3, $4), ($1, 'other', $2 + 10, 1, 1)`,
			id, rating, wins, losses); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = testDB.conn.Exec(`DELETE FROM users WHERE id = $1`, id) })
		return id
	}
	third := add("third", top+1, 0, 1)
	second := add("second", top+2, 1, 0)
	first := add("first", top+2, 3, 0)
	newcomer := add("newcomer", top+9, 0, 0)

	check := func(playerID string, limit int, ids []string, places []int) {
		t.Helper()
		got, err := testDB.Leaderboard(t.Context(), "durak", playerID, limit)
		if err != nil || len(got) != len(ids) {
			t.Fatalf("leaders = %+v, %v, want %d", got, err, len(ids))
		}
		for i, l := range got {
			if l.PlayerID != ids[i] || l.Place != places[i] {
				t.Errorf("row %d = %+v, want place %d", i, l, places[i])
			}
		}
	}
	check(first, 3, []string{first, second, third}, []int{1, 1, 3}) // the same rating: more wins first, one place
	check(third, 1, []string{first, third}, []int{1, 3})            // ranked lower than the table shows
	check(newcomer, 2, []string{first, second}, []int{1, 1})        // has not played yet

	if got, err := testDB.Leaderboard(t.Context(), "durak", third, 1); err != nil || got[1].Rating != top+1 || got[1].Wins != 0 || got[1].Losses != 1 {
		t.Errorf("own row = %+v, %v", got, err)
	}
}
