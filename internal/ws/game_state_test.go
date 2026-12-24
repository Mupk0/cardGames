package ws

import (
	"reflect"
	"testing"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gameLogic "github.com/example/cardgame-backend/internal/game"
)

func TestDealCardsToPlayers(t *testing.T) {
	tests := []struct {
		name      string
		hands     [][]string
		deck      []string
		wantHands [][]string
		wantDeck  []string
	}{
		{
			name:      "refills both hands from the top of the deck",
			hands:     [][]string{{"6S", "7S", "8S"}, {"6C", "7C", "8C", "9C"}},
			deck:      []string{"2D", "3D", "4D", "5D"},
			wantHands: [][]string{{"6S", "7S", "8S", "2D", "3D"}, {"6C", "7C", "8C", "9C", "4D"}},
			wantDeck:  []string{"5D"},
		},
		{
			name:      "does not deal to a player with enough cards",
			hands:     [][]string{{"6S", "7S", "8S", "9S", "10S", "JS"}, {"6C", "7C", "8C", "9C"}},
			deck:      []string{"2D", "3D"},
			wantHands: [][]string{{"6S", "7S", "8S", "9S", "10S", "JS"}, {"6C", "7C", "8C", "9C", "2D"}},
			wantDeck:  []string{"3D"},
		},
		{
			name:      "deals the trump card last when the deck is short",
			hands:     [][]string{{"6S"}, {"6C"}},
			deck:      []string{"2D", "2H"},
			wantHands: [][]string{{"6S", "2D", "2H"}, {"6C"}},
			wantDeck:  []string{},
		},
		{
			name:      "empty deck changes nothing",
			hands:     [][]string{{"6S"}, {}},
			deck:      []string{},
			wantHands: [][]string{{"6S"}, {}},
			wantDeck:  []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &db.GameModel{Deck: tt.deck}
			for _, h := range tt.hands {
				g.Players = append(g.Players, &db.PlayerModel{Hand: h})
			}
			dealCardsToPlayers(g)
			for i, p := range g.Players {
				if !reflect.DeepEqual(p.Hand, tt.wantHands[i]) {
					t.Errorf("hand %d = %v, want %v", i, p.Hand, tt.wantHands[i])
				}
			}
			if !reflect.DeepEqual(g.Deck, tt.wantDeck) {
				t.Errorf("deck = %v, want %v", g.Deck, tt.wantDeck)
			}
		})
	}
}

func TestDefenderCanBeatAttack(t *testing.T) {
	tests := []struct {
		name  string
		table map[string]string
		hand  []string
		want  bool
	}{
		{"higher card of the same suit", map[string]string{"6S": ""}, []string{"7S"}, true},
		{"trump beats another suit", map[string]string{"AS": ""}, []string{"2H"}, true},
		{"lower card and foreign suit", map[string]string{"8S": ""}, []string{"7S", "AC"}, false},
		{"one of several cards is enough", map[string]string{"AS": "", "AC": "", "6D": ""}, []string{"7D"}, true},
		{"empty hand", map[string]string{"6S": ""}, nil, false},
		{"empty table", nil, []string{"AS"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := defenderCanBeatAttack(&GameState{attackCards: tt.table}, &db.GameModel{TrumpCard: "3H"}, &db.PlayerModel{Hand: tt.hand})
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
	if defenderCanBeatAttack(&GameState{attackCards: map[string]string{"6S": ""}}, &db.GameModel{TrumpCard: "3H"}, nil) {
		t.Error("a missing defender cannot beat anything")
	}
}

func TestGameStateHydrationAndSnapshot(t *testing.T) {
	const gameID = "unit-snapshot"
	t.Cleanup(func() { clearGameState(gameID) })
	stored := &db.GameModel{
		CurrentRound:     3,
		TableCards:       map[string]string{"6S": "7S", "6C": ""},
		PendingAttacks:   []string{"6D"},
		LastDefendAttack: "6S",
		LastDefendCard:   "7S",
	}

	gs, isNew := ensureGameStateInitialized(gameID, stored)
	if !isNew {
		t.Fatal("the first call must create the state")
	}
	if again, isNew := ensureGameStateInitialized(gameID, stored); isNew || again != gs {
		t.Fatal("the second call must return the same state")
	}

	restored := &db.GameModel{CurrentRound: 3}
	snapshotGameState(gameID, restored)
	if !reflect.DeepEqual(restored, stored) {
		t.Errorf("snapshot = %+v, want %+v", restored, stored)
	}

	// The memory state must not share maps or slices with the models.
	gs.attackCards["6C"] = "9C"
	gs.pendingAttacks[0] = "6H"
	if stored.TableCards["6C"] != "" || restored.TableCards["6C"] != "" || stored.PendingAttacks[0] != "6D" || restored.PendingAttacks[0] != "6D" {
		t.Error("changing the memory state must not change the models")
	}
}

func TestSnapshotWithoutMemoryStateKeepsModel(t *testing.T) {
	g := &db.GameModel{TableCards: map[string]string{"6S": ""}, PendingAttacks: []string{"6C"}}
	snapshotGameState("unit-missing", g)
	if len(g.TableCards) != 1 || len(g.PendingAttacks) != 1 {
		t.Errorf("model changed: %+v", g)
	}
}

func TestBuildGameStateMessage(t *testing.T) {
	now := time.Now().UTC()
	g := &db.GameModel{
		CurrentPlayerID: "a", AttackerID: "a", DefenderID: "b", Phase: gameLogic.PhaseDefend,
		TrumpCard: "2H", Deck: []string{"3C", "2H"},
		StartTime: now.Add(-90 * time.Second), TurnStartTime: now.Add(-10 * time.Second),
	}
	gs := &GameState{lastDefendAttack: "6S", lastDefendCard: "7S"}

	msg := buildGameStateMessage("g", []string{"AS"}, g, nil, nil, nil, gs)
	if msg.Type != "game_state" || msg.Phase != "defend" || msg.DeckSize != 2 {
		t.Errorf("unexpected message: %+v", msg)
	}
	if msg.ElapsedTime < 90 || msg.ElapsedTime > 92 || msg.TurnElapsedTime < 10 || msg.TurnElapsedTime > 12 {
		t.Errorf("elapsed = %d, turn = %d, want about 90 and 10", msg.ElapsedTime, msg.TurnElapsedTime)
	}
	if msg.LastDefendedPair == nil || *msg.LastDefendedPair != (LastDefendedPair{"6S", "7S"}) {
		t.Errorf("last defended pair = %+v", msg.LastDefendedPair)
	}

	// Unset or future timestamps must not produce negative values.
	for _, start := range []time.Time{{}, now.Add(time.Hour)} {
		g.StartTime, g.TurnStartTime = start, start
		msg = buildGameStateMessage("g", nil, g, nil, nil, nil, nil)
		if msg.ElapsedTime != 0 || msg.TurnElapsedTime != 0 || msg.LastDefendedPair != nil {
			t.Errorf("start %v: elapsed = %d, turn = %d, pair = %v", start, msg.ElapsedTime, msg.TurnElapsedTime, msg.LastDefendedPair)
		}
	}
}
