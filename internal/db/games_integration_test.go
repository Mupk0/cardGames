//go:build integration

package db

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

var testDB *DB

func TestMain(m *testing.M) {
	var err error
	if testDB, err = Open(context.Background(), os.Getenv("DATABASE_URL"), Options{MaxOpenConns: 5, MaxIdleConns: 5}); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// Other packages use the same database at the same time, so the tests touch only their own games and
// never the lobby (its queries are covered by internal/ws).
func storedGame(t *testing.T) *GameModel {
	t.Helper()
	a, b := uuid.NewString(), uuid.NewString()
	now := time.Now().UTC().Truncate(time.Microsecond)
	g := &GameModel{
		ID: "db-test-" + a, Kind: "durak", PlayerIDs: []string{a, b}, Position: []byte(`{"deck": ["KD", "AS"], "round": 2}`), CurrentPlayerID: b,
		StartTime: now, TurnStartTime: now.Add(1000 * time.Hour), // far away: no other test sees it as expired
	}
	slices.Sort(g.PlayerIDs) // as they are loaded
	for _, id := range []string{a, b} {
		if _, err := testDB.conn.Exec(`INSERT INTO users (id, username, password_hash) VALUES ($1, $2, 'x')`, id, "db_"+id[:20]); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = testDB.conn.Exec(`DELETE FROM games WHERE id = $1`, g.ID)
		for _, id := range []string{a, b} {
			_, _ = testDB.conn.Exec(`DELETE FROM players WHERE id = $1`, id)
			_, _ = testDB.conn.Exec(`DELETE FROM users WHERE id = $1`, id)
		}
	})
	if err := testDB.CreateGame(t.Context(), g); err != nil {
		t.Fatal(err)
	}
	return g
}

func load(t *testing.T, id string) *GameModel {
	t.Helper()
	g, err := testDB.LoadGame(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestSavedGameIsLoadedUnchanged(t *testing.T) {
	want := storedGame(t)
	if got := load(t, want.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("loaded %+v\nsaved  %+v", got, want)
	}
	want.Position = []byte(`{"round": 3}`)
	if err := testDB.SaveGame(t.Context(), want, testEvent); err != nil {
		t.Fatal(err)
	}
	if got := load(t, want.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("after a move: loaded %+v\nsaved  %+v", got, want)
	}
	d := New(testDB.conn, 0) // without prepared statements
	if got, err := d.LoadGame(t.Context(), want.ID); err != nil || len(got.PlayerIDs) != 2 {
		t.Errorf("not prepared: %+v, %v", got, err)
	}
}

func TestFinishedGameCannotBeChanged(t *testing.T) {
	g := storedGame(t)
	loser := g.PlayerIDs[0]
	want := g.Position
	if id, err := testDB.GetActiveGameForPlayer(t.Context(), loser); err != nil || id != g.ID {
		t.Errorf("active game = %q, %v", id, err)
	}
	g.Finished, g.WinnerID = true, loser
	if err := testDB.SaveGame(t.Context(), g, testEvent); err != nil {
		t.Fatal(err)
	}
	g.Finished, g.WinnerID, g.Position = false, "", []byte(`{}`)
	if err := testDB.SaveGame(t.Context(), g, testEvent); !errors.Is(err, ErrGameFinished) {
		t.Errorf("error = %v, want ErrGameFinished", err)
	}
	if got := load(t, g.ID); !got.Finished || got.WinnerID != loser || string(got.Position) != string(want) {
		t.Errorf("the finished game was changed: %+v", got)
	}
	if id, err := testDB.GetActiveGameForPlayer(t.Context(), loser); err != nil || id != "" {
		t.Errorf("active game after the end = %q, %v", id, err)
	}
}

func TestGameLookups(t *testing.T) {
	g, finished := storedGame(t), storedGame(t)
	finished.Finished = true
	if err := testDB.SaveGame(t.Context(), finished, testEvent); err != nil {
		t.Fatal(err)
	}
	for limit, want := range map[time.Duration]bool{999 * time.Hour: false, 1001 * time.Hour: true} {
		turns, err := testDB.ListTurns(t.Context(), time.Now().Add(limit))
		var ids []string
		for _, turn := range turns {
			ids = append(ids, turn.GameID)
			if want := (Turn{GameID: g.ID, Kind: g.Kind, PlayerID: g.CurrentPlayerID, Start: g.TurnStartTime}); turn.GameID == g.ID &&
				(!turn.Start.Equal(want.Start) || turn.Kind != want.Kind || turn.PlayerID != want.PlayerID) {
				t.Errorf("turn = %+v, want %+v", turn, want)
			}
		}
		if err != nil || slices.Contains(ids, g.ID) != want {
			t.Errorf("limit %v: found = %v, %v", limit, !want, err)
		}
		if slices.Contains(ids, finished.ID) {
			t.Error("a finished game has no turn to expire")
		}
		if n, err := testDB.CountOverdueGames(t.Context(), time.Now().Add(limit)); err != nil || n != len(ids) {
			t.Errorf("limit %v: overdue games = %d, %v, want %d", limit, n, err, len(ids))
		}
	}
	ids, err := testDB.FilterFinishedGames(t.Context(), []string{g.ID, finished.ID, "unknown"})
	if err != nil || !slices.Equal(ids, []string{finished.ID}) {
		t.Errorf("finished = %v, %v", ids, err)
	}
	if n, err := testDB.CountActiveGames(t.Context()); err != nil || n < 1 {
		t.Errorf("active games = %d, %v", n, err)
	}
}

func TestListRatedGames(t *testing.T) {
	g, finished, friendly := storedGame(t), storedGame(t), storedGame(t)
	finished.Finished = true
	if err := testDB.SaveGame(t.Context(), finished, testEvent); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Conn().Exec(`UPDATE games SET rated = false WHERE id = $1`, friendly.ID); err != nil {
		t.Fatal(err)
	}
	listed, err := testDB.ListRatedGames(t.Context(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, listed := range listed.Games {
		if listed.ID == finished.ID || listed.ID == friendly.ID {
			t.Errorf("listed: %+v", listed)
		}
		if listed.ID == g.ID {
			found = true
			if len(listed.Players) != 2 || listed.Players[0].Username == "" || listed.Players[0].Rating == 0 || listed.DeckSize != 2 || listed.Kind != g.Kind {
				t.Errorf("game = %+v", listed)
			}
		}
	}
	if !found {
		t.Error("the game is not listed")
	}
}

// Strong players of one game must not push out another game. The kinds are not real, so no other test has games of them.
func TestListRatedGamesOfEveryKind(t *testing.T) {
	setKind := func(g *GameModel, kind string, rating int) {
		t.Helper()
		if _, err := testDB.Conn().Exec(`UPDATE games SET kind = $2 WHERE id = $1`, g.ID, kind); err != nil {
			t.Fatal(err)
		}
		if _, err := testDB.Conn().Exec(`INSERT INTO ratings (user_id, kind, rating) VALUES ($1, $2, $3)`, g.PlayerIDs[0], kind, rating); err != nil {
			t.Fatal(err)
		}
	}
	strongest, strong, third, weak, friendly := storedGame(t), storedGame(t), storedGame(t), storedGame(t), storedGame(t)
	setKind(third, "test_a", 2500)
	setKind(strongest, "test_a", 2900)
	setKind(strong, "test_a", 2700)
	setKind(weak, "test_b", 1000)
	setKind(friendly, "test_b", 2900)
	if _, err := testDB.Conn().Exec(`UPDATE games SET rated = false WHERE id = $1`, friendly.ID); err != nil {
		t.Fatal(err)
	}
	listed, err := testDB.ListRatedGames(t.Context(), 2)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, g := range listed.Games {
		if g.Kind == "test_a" || g.Kind == "test_b" {
			ids = append(ids, g.ID)
		}
	}
	if want := []string{strongest.ID, strong.ID, weak.ID}; !slices.Equal(ids, want) {
		t.Errorf("games = %v, want %v", ids, want)
	}
	if listed.ByKind["test_a"] != 3 || listed.ByKind["test_b"] != 1 {
		t.Errorf("numbers = %v", listed.ByKind)
	}
}

// The query changes all games, also those of other tests, so it is rolled back.
func TestRestartTurnsQuery(t *testing.T) {
	expired, future, finished := storedGame(t), storedGame(t), storedGame(t)
	old, now := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond), time.Now().UTC().Truncate(time.Microsecond)
	finished.Finished = true
	if err := testDB.SaveGame(t.Context(), finished, testEvent); err != nil {
		t.Fatal(err)
	}
	tx, err := testDB.conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE games SET turn_start_time = $1 WHERE id IN ($2, $3)`, old, expired.ID, finished.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(sqlRestartTurns, now); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]time.Time{expired.ID: now, future.ID: future.TurnStartTime, finished.ID: old} {
		var got time.Time
		if err := tx.QueryRow(`SELECT turn_start_time FROM games WHERE id = $1`, id).Scan(&got); err != nil || !got.Equal(want) {
			t.Errorf("turn started at %v, want %v (%v)", got, want, err)
		}
	}
}
