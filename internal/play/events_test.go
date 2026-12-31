package play

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/game/durak"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/store/storetest"
)

func decodeState(t *testing.T, data []byte) (st durak.State) {
	t.Helper()
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

// wantEvents compares the log without the positions, and its last position with the saved game.
func wantEvents(t *testing.T, gameID string, want ...db.GameEvent) []storetest.Event {
	t.Helper()
	events := loadEvents(t, gameID)
	if len(events) != len(want) {
		t.Fatalf("%d events, want %d: %+v", len(events), len(want), events)
	}
	for i, e := range events {
		var got, details any
		if e.Details != nil {
			if err := json.Unmarshal(e.Details, &got); err != nil {
				t.Fatal(err)
			}
		}
		if want[i].Details != nil {
			if err := json.Unmarshal(want[i].Details, &details); err != nil {
				t.Fatal(err)
			}
		}
		if e.Action != want[i].Action || e.PlayerID != want[i].PlayerID || !reflect.DeepEqual(got, details) {
			t.Errorf("event %d = %s %s %s, want %s %s %s", i+1,
				e.Action, e.PlayerID, e.Details, want[i].Action, want[i].PlayerID, want[i].Details)
		}
	}
	if last, saved := decodeState(t, events[len(events)-1].Position), loadGame(t, gameID).State; !reflect.DeepEqual(last, saved) {
		t.Errorf("last position = %+v, saved game = %+v", last, saved)
	}
	return events
}

// The commands of the log, applied to its first position, must lead to the same positions.
func TestMovesAreLoggedAndCanBeReplayed(t *testing.T) {
	ctx := context.Background()
	gameID, attacker, defender := createGame(t, []string{"6S", "6C", "9D"}, []string{"7S", "7C", "8D"}, []string{"10S", "JS", "QS", "KS", "AS", "10C", "2H"})
	playCard(ctx, svc, attacker, "6S", "")
	playCard(ctx, svc, attacker, "6C", "")
	unselectCard(ctx, svc, attacker, "6C")
	playCard(ctx, svc, defender, "7S", "6S") // against the rules: not in the log
	endTurn(ctx, svc, attacker)
	playCard(ctx, svc, defender, "7S", "6S")
	endTurn(ctx, svc, attacker)

	events := wantEvents(t, gameID,
		db.GameEvent{Action: db.EventStart},
		db.GameEvent{Action: message.TypePlayCard, PlayerID: attacker, Details: []byte(`{"card":"6S"}`)},
		db.GameEvent{Action: message.TypePlayCard, PlayerID: attacker, Details: []byte(`{"card":"6C"}`)},
		db.GameEvent{Action: message.TypeUnselectCard, PlayerID: attacker, Details: []byte(`{"card":"6C"}`)},
		db.GameEvent{Action: message.TypeEndTurn, PlayerID: attacker},
		db.GameEvent{Action: message.TypePlayCard, PlayerID: defender, Details: []byte(`{"card":"7S","attack_card":"6S"}`)},
		db.GameEvent{Action: message.TypeEndTurn, PlayerID: attacker},
	)
	position, err := games.All().Decode(games.Durak, events[0].Position)
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range events[1:] {
		command := message.Message{}
		if e.Details != nil {
			if err := json.Unmarshal(e.Details, &command); err != nil {
				t.Fatal(err)
			}
		}
		command["type"] = e.Action
		move, err := message.Decode(command)
		if err != nil {
			t.Fatalf("event %d: %v", i+2, err)
		}
		if _, err := position.Move(e.PlayerID, move.(message.Move)); err != nil {
			t.Fatalf("event %d: %v", i+2, err)
		}
		replayed, err := json.Marshal(position)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := decodeState(t, replayed), decodeState(t, e.Position); !reflect.DeepEqual(got, want) {
			t.Errorf("event %d: replayed %+v, logged %+v", i+2, got, want)
		}
	}
}

func TestEndOfGameIsLogged(t *testing.T) {
	ctx := context.Background()
	start := db.GameEvent{Action: db.EventStart}

	t.Run("last move", func(t *testing.T) {
		gameID, attacker, _ := createGame(t, []string{"6S"}, []string{"7C", "9D"}, nil)
		playCard(ctx, svc, attacker, "6S", "")
		endTurn(ctx, svc, attacker)
		if !loadGame(t, gameID).Finished {
			t.Fatal("the game is not finished")
		}
		wantEvents(t, gameID, start,
			db.GameEvent{Action: message.TypePlayCard, PlayerID: attacker, Details: []byte(`{"card":"6S"}`)},
			db.GameEvent{Action: message.TypeEndTurn, PlayerID: attacker})
	})
	t.Run("give up", func(t *testing.T) {
		gameID, _, defender := createGame(t, []string{"6S"}, []string{"7S"}, nil)
		attachConn(t, defender)
		svc.GiveUp(ctx, defender)
		wantEvents(t, gameID, start, db.GameEvent{Action: message.FinishReasonGiveUp, PlayerID: defender})
	})
	t.Run("missed turns", func(t *testing.T) {
		gameID, attacker, _ := createGame(t, []string{"6S", "9D"}, []string{"7S", "8D"}, nil)
		svc.handleTurnTimeout(ctx, gameID, loadForPlay(t, gameID))
		g := loadForPlay(t, gameID)
		for range maxMissedTurns - 1 {
			svc.inMemory(gameID).recordMissedTurn(g.CurrentPlayerID)
		}
		svc.handleTurnTimeout(ctx, gameID, g)
		wantEvents(t, gameID, start,
			db.GameEvent{Action: db.EventTimeout, PlayerID: attacker, Details: []byte(`{"action":"attack","cards":["6S"]}`)},
			db.GameEvent{Action: message.FinishReasonMissedTurns, PlayerID: loadGame(t, gameID).DefenderID})
	})
}

func TestUnsavedMoveIsNotLogged(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	gameID, attacker, _ := createGame(t, []string{"6S"}, []string{"7S"}, nil)
	release := blockSaves(t, gameID)
	time.AfterFunc(50*time.Millisecond, cancel)
	playCard(ctx, svc, attacker, "6S", "")
	release()
	wantEvents(t, gameID, db.GameEvent{Action: db.EventStart})
}
