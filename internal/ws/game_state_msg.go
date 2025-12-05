// Package ws provides optimized game state message structures.
package ws

import (
	"github.com/example/cardgame-backend/internal/db"
)

// GameStateMessage represents the structure of a game state message sent to clients.
// Using a struct instead of map[string]interface{} provides better performance
// and type safety during JSON serialization.
type GameStateMessage struct {
	Type           string                 `json:"type"`
	GameID         string                 `json:"game_id"`
	Hand           []string               `json:"hand"`
	Round          int                    `json:"round"`
	CurrentPlayer  string                 `json:"current_player"`
	AttackerID     string                 `json:"attacker_id"`
	DefenderID     string                 `json:"defender_id"`
	Phase          string                 `json:"phase"` // Serialized as string for JSON
	TrumpSuit      string                 `json:"trump_suit"`
	DeckSize       int                    `json:"deck_size"`
	TableCards     map[string]string      `json:"table_cards"`
	PendingAttacks []string               `json:"pending_attacks"`
	Scores         map[string]int         `json:"scores"`
	Players        []PlayerInfo           `json:"players"`
	Finished       bool                   `json:"finished"`
	Winner         string                 `json:"winner"`
}

// PlayerInfo represents player information in game state messages.
type PlayerInfo struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Score    int    `json:"score"`
}

// buildGameStateMessage efficiently builds a game state message structure.
// This is more efficient than building a map[string]interface{}.
func buildGameStateMessage(
	gameID string,
	playerHand []string,
	gameState *db.GameModel,
	tableCards map[string]string,
	pendingAttacks []string,
	players []PlayerInfo,
) *GameStateMessage {
	// Build scores map
	scores := make(map[string]int, len(gameState.Players))
	for _, p := range gameState.Players {
		scores[p.ID] = p.Score
	}

	return &GameStateMessage{
		Type:           "game_state",
		GameID:         gameID,
		Hand:           playerHand,
		Round:          gameState.CurrentRound,
		CurrentPlayer:  gameState.CurrentPlayerID,
		AttackerID:     gameState.AttackerID,
		DefenderID:     gameState.DefenderID,
		Phase:          gameState.Phase.String(), // Convert to string for JSON
		TrumpSuit:      gameState.TrumpSuit,
		DeckSize:       len(gameState.Deck),
		TableCards:     tableCards,
		PendingAttacks: pendingAttacks,
		Scores:         scores,
		Players:        players,
		Finished:       gameState.Finished,
		Winner:         gameState.WinnerID,
	}
}

