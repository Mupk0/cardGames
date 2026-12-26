package play

import (
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/message"
)

// buildGameStateMessage efficiently builds a game state message structure.
// This is more efficient than building a map[string]interface{}.
func buildGameStateMessage(
	gameID string,
	playerHand []string,
	gameState *db.GameModel,
	tableCards map[string]string,
	pendingAttacks []string,
	players []message.Player,
) *message.GameState {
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
	var lastDefendedPair *message.DefendedPair
	if gameState.LastDefendAttack != "" && gameState.LastDefendCard != "" {
		lastDefendedPair = &message.DefendedPair{
			AttackCard: gameState.LastDefendAttack,
			DefendCard: gameState.LastDefendCard,
		}
	}

	return &message.GameState{
		Type:             message.TypeGameState,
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
