package play

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/google/uuid"
)

func TestTimesOfTheTable(t *testing.T) {
	now := time.Now().UTC()
	position, err := games.All().New(games.Durak, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	g := &game{position: position, GameModel: &db.GameModel{CurrentPlayerID: "a", StartTime: now.Add(-90 * time.Second), TurnStartTime: now.Add(-10 * time.Second)}}
	if table := svc.table(t.Context(), g); table.ElapsedTime < 90 || table.ElapsedTime > 92 || table.TurnElapsedTime < 10 || table.TurnElapsedTime > 12 {
		t.Errorf("elapsed = %d, turn = %d, want about 90 and 10", table.ElapsedTime, table.TurnElapsedTime)
	}
	// Unset or future timestamps must not produce negative values
	for _, start := range []time.Time{{}, now.Add(time.Hour)} {
		g.StartTime, g.TurnStartTime = start, start
		if table := svc.table(t.Context(), g); table.ElapsedTime != 0 || table.TurnElapsedTime != 0 {
			t.Errorf("start %v: elapsed = %d, turn = %d", start, table.ElapsedTime, table.TurnElapsedTime)
		}
	}
}

func TestUnreadableGameIsNotPlayed(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]func(*db.GameModel){
		"unknown kind":     func(g *db.GameModel) { g.Kind = "chess" },
		"unknown position": func(g *db.GameModel) { g.Position = []byte(`{"players":[]}`) },
	} {
		id, player := "it-"+uuid.NewString(), createUser(t)
		in := attachConn(t, player)
		stored := &db.GameModel{ID: id, Kind: games.Durak, PlayerIDs: []string{player}, Position: []byte(`{}`), CurrentPlayerID: player}
		change(stored)
		if err := repo.CreateGame(ctx, stored); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { deleteGame(id) })
		endTurn(ctx, svc, player)
		if got := readError(t, in); !strings.Contains(got, "active game") {
			t.Errorf("%s: error = %q", name, got)
		}
	}
}

// The end of a game must not make the server forget the next game of its players.
func TestForgetGame(t *testing.T) {
	s := New(Config{})
	s.rememberGame("a", "old")
	s.rememberGame("b", "old")
	s.rememberGame("b", "old")
	s.rememberGame("a", "new")
	s.clearGameState("old")
	s.clearGameState("unknown")
	if len(s.states.gameOf) != 1 || s.states.gameOf["a"] != "new" || len(s.states.byID) != 1 || s.states.byID["new"] == nil {
		t.Errorf("left: %v, %v", s.states.gameOf, s.states.byID)
	}
}
