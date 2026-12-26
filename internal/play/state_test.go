package play

import (
	"reflect"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/message"
)

func TestRulesStateRoundTrip(t *testing.T) {
	stored := &db.GameModel{
		Players:      []*db.PlayerModel{{ID: "a", Hand: []string{"6S", "6C"}}, {ID: "b", Hand: []string{"7S"}}},
		CurrentRound: 3, CurrentPlayerID: "b", AttackerID: "a", DefenderID: "b", Phase: gameLogic.PhaseDefend,
		TrumpCard: "2H", Deck: []string{"3C", "2H"}, PendingAttacks: []string{"6D"}, DiscardedCards: []string{"KS"},
		TableCards: map[string]string{"6H": "7H", "6D": ""}, LastDefendAttack: "9S", LastDefendCard: "10S",
	}
	restored := &db.GameModel{TrumpCard: "2H", Players: []*db.PlayerModel{{ID: "a"}, {ID: "b"}}}
	applyRulesState(restored, rulesState(stored))
	if !reflect.DeepEqual(restored, stored) {
		t.Errorf("restored %+v, want %+v", restored, stored)
	}

	st := rulesState(stored)
	st.Players[0].Hand[0], st.Pending[0], st.Table["6D"] = "AS", "AS", "AS"
	if !reflect.DeepEqual(restored, stored) {
		t.Error("the position must not share its hands and table with the model")
	}
}

func TestBuildGameStateMessage(t *testing.T) {
	now := time.Now().UTC()
	g := &db.GameModel{
		CurrentPlayerID: "a", AttackerID: "a", DefenderID: "b", Phase: gameLogic.PhaseDefend,
		TrumpCard: "2H", Deck: []string{"3C", "2H"},
		StartTime: now.Add(-90 * time.Second), TurnStartTime: now.Add(-10 * time.Second),
		LastDefendAttack: "6S", LastDefendCard: "7S",
	}
	msg := buildGameStateMessage("g", []string{"AS"}, g, nil, nil, nil)
	if msg.Type != "game_state" || msg.Phase != "defend" || msg.DeckSize != 2 {
		t.Errorf("unexpected message: %+v", msg)
	}
	if msg.ElapsedTime < 90 || msg.ElapsedTime > 92 || msg.TurnElapsedTime < 10 || msg.TurnElapsedTime > 12 {
		t.Errorf("elapsed = %d, turn = %d, want about 90 and 10", msg.ElapsedTime, msg.TurnElapsedTime)
	}
	if msg.LastDefendedPair == nil || *msg.LastDefendedPair != (message.DefendedPair{AttackCard: "6S", DefendCard: "7S"}) {
		t.Errorf("last defended pair = %+v", msg.LastDefendedPair)
	}
	g.Finished = true // the players see the move that has ended the game
	if msg = buildGameStateMessage("g", nil, g, nil, nil, nil); msg.LastDefendedPair == nil {
		t.Error("no last defended pair in a finished game")
	}
	g.Finished = false

	// Unset or future timestamps must not produce negative values.
	for _, start := range []time.Time{{}, now.Add(time.Hour)} {
		g.StartTime, g.TurnStartTime = start, start
		msg = buildGameStateMessage("g", nil, g, nil, nil, nil)
		if msg.ElapsedTime != 0 || msg.TurnElapsedTime != 0 {
			t.Errorf("start %v: elapsed = %d, turn = %d", start, msg.ElapsedTime, msg.TurnElapsedTime)
		}
	}
}

// The rules know nothing about the messages, so nothing but this test keeps their phases the same.
func TestPhasesAreTheSameInMessages(t *testing.T) {
	for phase, want := range map[gameLogic.GamePhase]string{
		gameLogic.PhaseAttack:   message.PhaseAttack,
		gameLogic.PhaseDefend:   message.PhaseDefend,
		gameLogic.PhasePickup:   message.PhasePickup,
		gameLogic.PhaseFinished: message.PhaseFinished,
	} {
		if phase.String() != want {
			t.Errorf("phase %q is sent as %q", phase, want)
		}
	}
}
