package db

import (
	"strings"
	"testing"

	gameLogic "github.com/example/cardgame-backend/internal/game"
)

func TestValidateGameModelForPersistence_nil(t *testing.T) {
	if err := validateGameModelForPersistence(nil); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateGameModelForPersistence_invalidGameID(t *testing.T) {
	g := &GameModel{ID: "bad id"}
	if err := validateGameModelForPersistence(g); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateGameModelForPersistence_invalidPlayerID(t *testing.T) {
	g := &GameModel{
		ID:      "game1",
		Players: []*PlayerModel{{ID: "not-uuid", Hand: nil}},
	}
	if err := validateGameModelForPersistence(g); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateGameModelForPersistence_invalidTrump(t *testing.T) {
	uid := "550e8400-e29b-41d4-a716-446655440000"
	g := &GameModel{
		ID:        "g1",
		TrumpCard: "ZZ",
		Players:   []*PlayerModel{{ID: uid, Hand: nil}},
	}
	if err := validateGameModelForPersistence(g); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateGameModelForPersistence_validMinimal(t *testing.T) {
	uid := "550e8400-e29b-41d4-a716-446655440000"
	g := &GameModel{
		ID:              "g1",
		CurrentPlayerID: uid,
		AttackerID:      uid,
		DefenderID:      uid,
		Phase:           gameLogic.PhaseAttack,
		TrumpCard:       "AS",
		Deck:            []string{"KD", "AS"},
		PendingAttacks:  nil,
		DiscardedCards:  nil,
		TableCards:      map[string]string{"2H": "3H"},
		Players: []*PlayerModel{
			{ID: uid, Hand: []string{"10C"}},
			{ID: "6ba7b810-9dad-11d1-80b4-00c04fd430c8", Hand: nil},
		},
	}
	if err := validateGameModelForPersistence(g); err != nil {
		t.Fatal(err)
	}
}

func TestValidateGameModelForPersistence_tableDefendInvalid(t *testing.T) {
	uid := "550e8400-e29b-41d4-a716-446655440000"
	g := &GameModel{
		ID:      "g1",
		Players: []*PlayerModel{{ID: uid, Hand: nil}},
		TableCards: map[string]string{
			"AS": "bad",
		},
	}
	if err := validateGameModelForPersistence(g); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateGameModelForPersistence_gameIDTooLong(t *testing.T) {
	uid := "550e8400-e29b-41d4-a716-446655440000"
	g := &GameModel{
		ID:      strings.Repeat("a", 101),
		Players: []*PlayerModel{{ID: uid, Hand: nil}},
	}
	if err := validateGameModelForPersistence(g); err == nil {
		t.Fatal("want error")
	}
}
