package play

import (
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
)

// GameStateMessage represents the structure of a game state message sent to clients.
// Using a struct instead of map[string]interface{} provides better performance
// and type safety during JSON serialization.
type GameStateMessage struct {
	Type             string            `json:"type"`
	GameID           string            `json:"game_id"`
	Hand             []string          `json:"hand"`
	Round            int               `json:"round"`
	CurrentPlayer    string            `json:"current_player"`
	AttackerID       string            `json:"attacker_id"`
	DefenderID       string            `json:"defender_id"`
	Phase            string            `json:"phase"`      // The attacker gets "defend" instead of "pickup", see visiblePhase
	TrumpCard        string            `json:"trump_card"` // The actual trump card (last card in deck)
	DeckSize         int               `json:"deck_size"`
	TableCards       map[string]string `json:"table_cards"`
	PendingAttacks   []string          `json:"pending_attacks"`       // Selected but not yet played cards; sent to the attacker only
	PendingCount     int               `json:"pending_attacks_count"` // Number of selected cards; sent to both players
	Players          []PlayerInfo      `json:"players"`
	Finished         bool              `json:"finished"`
	Winner           string            `json:"winner"`
	FinishReason     string            `json:"finish_reason,omitempty"`      // Why the game has ended, see reasonCards
	ElapsedTime      int               `json:"elapsed_time"`                 // Elapsed time in seconds since game started
	TurnElapsedTime  int               `json:"turn_elapsed_time"`            // Elapsed time in seconds for current player's turn
	TurnTimeout      int               `json:"turn_timeout"`                 // Seconds a player has for a turn
	MissedTurns      int               `json:"missed_turns"`                 // How many turns in a row the receiver has missed
	MaxMissedTurns   int               `json:"max_missed_turns"`             // After so many the game is lost
	LastDefendedPair *LastDefendedPair `json:"last_defended_pair,omitempty"` // Last attack/defend card pair
}

// LastDefendedPair represents the last attack card that was defended and the card used to defend it
type LastDefendedPair struct {
	AttackCard string `json:"attack_card"`
	DefendCard string `json:"defend_card"`
}

// PlayerInfo represents player information in game state messages.
type PlayerInfo struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	HandSize int    `json:"hand_size"` // Number of cards in player's hand (for displaying face-down cards)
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
	// Calculate elapsed time in seconds
	// Ensure both times are in UTC to avoid timezone issues
	var elapsedTime int
	if gameState.StartTime.IsZero() {
		// StartTime not set, elapsed time is 0
		elapsedTime = 0
	} else {
		// Convert both times to UTC for accurate comparison
		nowUTC := time.Now().UTC()
		startTimeUTC := gameState.StartTime.UTC()
		duration := nowUTC.Sub(startTimeUTC)
		elapsedTime = int(duration.Seconds())

		// Ensure non-negative (shouldn't happen, but safety check)
		if elapsedTime < 0 {
			elapsedTime = 0
		}
	}

	// Calculate turn elapsed time in seconds
	var turnElapsedTime int
	if gameState.TurnStartTime.IsZero() || gameState.CurrentPlayerID == "" {
		// TurnStartTime not set or no current player, turn elapsed time is 0
		turnElapsedTime = 0
	} else {
		// Convert both times to UTC for accurate comparison
		nowUTC := time.Now().UTC()
		turnStartTimeUTC := gameState.TurnStartTime.UTC()
		duration := nowUTC.Sub(turnStartTimeUTC)
		turnElapsedTime = int(duration.Seconds())

		// Ensure non-negative (shouldn't happen, but safety check)
		if turnElapsedTime < 0 {
			turnElapsedTime = 0
		}
	}

	// Build last defended pair if available. A finished game has it too: the last move is shown to both players
	var lastDefendedPair *LastDefendedPair
	if gameState.LastDefendAttack != "" && gameState.LastDefendCard != "" {
		lastDefendedPair = &LastDefendedPair{
			AttackCard: gameState.LastDefendAttack,
			DefendCard: gameState.LastDefendCard,
		}
	}

	return &GameStateMessage{
		Type:             "game_state",
		GameID:           gameID,
		Hand:             playerHand,
		Round:            gameState.CurrentRound,
		CurrentPlayer:    gameState.CurrentPlayerID,
		AttackerID:       gameState.AttackerID,
		DefenderID:       gameState.DefenderID,
		Phase:            gameState.Phase.String(), // Convert to string for JSON
		TrumpCard:        gameState.TrumpCard,
		DeckSize:         len(gameState.Deck),
		TableCards:       tableCards,
		PendingAttacks:   pendingAttacks,
		Players:          players,
		Finished:         gameState.Finished,
		Winner:           gameState.WinnerID,
		FinishReason:     gameState.FinishReason,
		ElapsedTime:      elapsedTime,
		TurnElapsedTime:  turnElapsedTime,
		LastDefendedPair: lastDefendedPair,
	}
}
