//go:build integration

package db

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/google/uuid"
)

// Other packages use the same database at the same time, so the tests touch only their own games and
// never the lobby (its queries are covered by internal/ws).
func storedGame(t *testing.T) *GameModel {
	t.Helper()
	if Conn == nil {
		dsn := os.Getenv("DATABASE_URL")
		if dsn == "" {
			t.Fatal("DATABASE_URL is required for integration tests")
		}
		InitDB(dsn)
	}
	a, b := uuid.NewString(), uuid.NewString()
	now := time.Now().UTC().Truncate(time.Microsecond)
	g := &GameModel{
		ID: "db-test-" + a, CurrentRound: 2, CurrentPlayerID: b, AttackerID: a, DefenderID: b,
		Phase: gameLogic.PhaseDefend, TrumpCard: "AS", Deck: []string{"KD", "AS"},
		PendingAttacks: []string{"5C"}, DiscardedCards: []string{"6C", "7C"},
		TableCards: map[string]string{"2H": "3H", "2D": ""}, LastDefendAttack: "2H", LastDefendCard: "3H",
		StartTime: now, TurnStartTime: now.Add(1000 * time.Hour), // far away: no other test sees it as expired
		Players: []*PlayerModel{{ID: a, Hand: []string{"10C"}}, {ID: b, Hand: []string{}}},
	}
	for _, id := range []string{a, b} {
		if _, err := Conn.Exec(`INSERT INTO users (id, username, password_hash) VALUES ($1, $2, 'x')`, id, "db_"+id[:20]); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = Conn.Exec(`DELETE FROM games WHERE id = $1`, g.ID)
		for _, id := range []string{a, b} {
			_, _ = Conn.Exec(`DELETE FROM players WHERE id = $1`, id)
			_, _ = Conn.Exec(`DELETE FROM users WHERE id = $1`, id)
		}
	})
	if err := SaveGame(t.Context(), g); err != nil {
		t.Fatal(err)
	}
	return g
}

func load(t *testing.T, id string) *GameModel {
	t.Helper()
	g, err := LoadGame(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(g.Players, func(x, y *PlayerModel) int { return len(y.Hand) - len(x.Hand) })
	return g
}

func TestSavedGameIsLoadedUnchanged(t *testing.T) {
	want := storedGame(t)
	if got := load(t, want.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("loaded %+v\nsaved  %+v", got, want)
	}
	if err := PrepareStatements(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer ClosePreparedStatements()
	if got := load(t, want.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("prepared statements: loaded %+v\nsaved  %+v", got, want)
	}
}

func TestFinishedGameCannotBeChanged(t *testing.T) {
	g := storedGame(t)
	loser := g.Players[0].ID
	if id, err := GetActiveGameForPlayer(t.Context(), loser); err != nil || id != g.ID {
		t.Errorf("active game = %q, %v", id, err)
	}
	g.Finished, g.WinnerID, g.Phase = true, loser, gameLogic.PhaseFinished
	if err := SaveGame(t.Context(), g); err != nil {
		t.Fatal(err)
	}
	g.Finished, g.WinnerID, g.Players[0].Hand = false, "", nil
	if err := SaveGame(t.Context(), g); !errors.Is(err, ErrGameFinished) {
		t.Errorf("error = %v, want ErrGameFinished", err)
	}
	if got := load(t, g.ID); !got.Finished || got.WinnerID != loser || len(got.Players[0].Hand) != 1 {
		t.Errorf("the finished game was changed: %+v", got)
	}
	if id, err := GetActiveGameForPlayer(t.Context(), loser); err != nil || id != "" {
		t.Errorf("active game after the end = %q, %v", id, err)
	}
}

func TestGameLookups(t *testing.T) {
	g, finished := storedGame(t), storedGame(t)
	finished.Finished = true
	if err := SaveGame(t.Context(), finished); err != nil {
		t.Fatal(err)
	}
	for limit, want := range map[time.Duration]bool{999 * time.Hour: false, 1001 * time.Hour: true} {
		ids, err := GetExpiredGames(t.Context(), time.Now().Add(limit))
		if err != nil || slices.Contains(ids, g.ID) != want {
			t.Errorf("limit %v: found = %v, %v", limit, !want, err)
		}
		if slices.Contains(ids, finished.ID) {
			t.Error("a finished game has no turn to expire")
		}
	}
	ids, err := FilterFinishedGames(t.Context(), []string{g.ID, finished.ID, "unknown"})
	if err != nil || !slices.Equal(ids, []string{finished.ID}) {
		t.Errorf("finished = %v, %v", ids, err)
	}
	if n, err := CountActiveGames(t.Context()); err != nil || n < 1 {
		t.Errorf("active games = %d, %v", n, err)
	}
}

func TestMoveDoesNotChangeConnectedFlag(t *testing.T) {
	g := storedGame(t)
	if err := UpdatePlayerConnected(t.Context(), g.Players[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if err := SaveGame(t.Context(), g); err != nil { // the model still says "not connected"
		t.Fatal(err)
	}
	if got := load(t, g.ID); !got.Players[0].Connected || got.Players[1].Connected {
		t.Errorf("connected = %v, %v, want true, false", got.Players[0].Connected, got.Players[1].Connected)
	}
}
