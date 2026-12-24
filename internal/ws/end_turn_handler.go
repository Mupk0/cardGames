package ws

import (
	"context"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/util"
)

// handleEndTurn commits the attacker's pending cards to the board and switches to defend phase
func handleEndTurn(ctx context.Context, playerID string) {
	// Find which game this player is in
	gameState, gameID, unlock := lockPlayerGame(ctx, playerID)
	if gameState == nil {
		util.LogWarnContext(ctx, "Player not in any active game", "player_id", playerID)
		sendErrorToPlayer(ctx, playerID, "You are not in any active game")
		return
	}
	defer unlock()
	util.LogInfoContext(ctx, "Found game for player", "player_id", playerID, "game_id", gameID)

	if gameState.Finished {
		sendErrorToPlayer(ctx, playerID, "Game is finished")
		return
	}

	// Check if it's attacker's turn
	if gameState.AttackerID != playerID {
		util.LogWarnContext(ctx, "Player is not the attacker", "player_id", playerID, "attacker_id", gameState.AttackerID)
		sendErrorToPlayer(ctx, playerID, "Not your turn to end")
		return
	}

	if gameState.Phase != gameLogic.PhaseAttack {
		util.LogWarnContext(ctx, "Game phase is not attack", "player_id", playerID, "game_id", gameID, "phase", gameState.Phase)
		sendErrorToPlayer(ctx, playerID, "You can only end turn during attack phase")
		return
	}

	// Get game state - ensure it exists and is properly initialized
	gs, isNew := ensureGameStateInitialized(gameID, gameState)
	if isNew {
		util.LogWarnContext(ctx, "Game state was missing, initialized it", "game_id", gameID)
	}

	// Lock game state for modifications
	gs.Lock()

	// Check if there are pending attacks
	if len(gs.pendingAttacks) == 0 {
		gs.Unlock()
		util.LogWarnContext(ctx, "No pending attacks for player", "player_id", playerID, "game_id", gameID)
		sendErrorToPlayer(ctx, playerID, "No cards selected to attack with")
		return
	}
	util.LogInfoContext(ctx, "Player has pending attacks", "player_id", playerID, "game_id", gameID, "pending_attacks", len(gs.pendingAttacks))

	// Verify player has all pending cards in hand
	player := findPlayerInGame(gameState, playerID)
	if player == nil {
		gs.Unlock()
		sendErrorToPlayer(ctx, playerID, "Player not found in game")
		return
	}

	// Remove pending cards from hand and add to board
	for _, card := range gs.pendingAttacks {
		// Find and remove card from hand
		cardIndex := -1
		for i, c := range player.Hand {
			if c == card {
				cardIndex = i
				break
			}
		}
		if cardIndex == -1 {
			util.LogWarnContext(ctx, "Player doesn't have card in hand", "player_id", playerID, "game_id", gameID, "card", card)
			continue
		}
		player.Hand = append(player.Hand[:cardIndex], player.Hand[cardIndex+1:]...)
		// Add to board (not defended yet)
		gs.attackCards[card] = ""
	}

	// Clear pending attacks
	gs.pendingAttacks = make([]string, 0)
	gameState.PendingAttacks = make([]string, 0) // Sync to database model

	// Check if defender can defend any attack card (need to check before unlocking)
	defender := findPlayerInGame(gameState, gameState.DefenderID)
	canDefend := false
	if defender != nil {
		for attackCard := range gs.attackCards {
			for _, card := range defender.Hand {
				// Derive trump suit from trump card
				trumpSuit := gameLogic.GetCardSuit(gameState.TrumpCard)
				if gameLogic.CanBeat(attackCard, card, trumpSuit) {
					canDefend = true
					break
				}
			}
			if canDefend {
				break
			}
		}
	}

	// Unlock before saving and broadcasting (broadcastGameState will lock again)
	gs.Unlock()

	// Switch to defend phase - defender must defend now
	gameState.Phase = gameLogic.PhaseDefend
	gameState.CurrentPlayerID = gameState.DefenderID
	gameState.TurnStartTime = time.Now().UTC() // Reset turn start time for defender
	util.LogInfoContext(ctx, "End turn: Switched to defend phase", "game_id", gameID, "defender_id", gameState.DefenderID)

	// If defender can't defend, switch to pickup phase
	if !canDefend {
		gameState.Phase = gameLogic.PhasePickup
	}

	// Save game state
	if err := persistGame(ctx, gameID, gameState); err != nil {
		util.LogErrorContext(ctx, "Error saving game after end turn", err, "player_id", playerID, "game_id", gameID)
		sendErrorToPlayer(ctx, playerID, "Error saving game state")
		return
	}

	gs.recordPlayedTurn(playerID)

	// Check win condition: if player has no cards and defender can't beat, they win
	if len(player.Hand) == 0 {
		if !defenderCanBeatAttack(gs, gameState, defender) && checkDurakWinCondition(ctx, gameState, gameID) {
			return
		}
	}

	// Broadcast game state
	util.LogDebugContext(ctx, "Broadcasting game state to all players", "game_id", gameID)
	for _, p := range gameState.Players {
		broadcastGameState(ctx, p.ID, gameState)
	}
	util.LogInfoContext(ctx, "End turn completed successfully", "player_id", playerID, "game_id", gameID)
}

func defenderCanBeatAttack(gs *GameState, gameState *db.GameModel, defender *db.PlayerModel) bool {
	// Check if defender can beat attack cards before checking win condition
	// Reload game state to get latest attack cards
	gs.Lock()
	attackCardsOnBoard := make(map[string]string)
	for attackCard, defendCard := range gs.attackCards {
		attackCardsOnBoard[attackCard] = defendCard
	}
	gs.Unlock()

	// Check if defender can beat any attack card on the board
	defenderCanBeat := false
	if defender != nil && len(attackCardsOnBoard) > 0 {
		trumpSuit := gameLogic.GetCardSuit(gameState.TrumpCard)
		for attackCard := range attackCardsOnBoard {
			for _, card := range defender.Hand {
				if gameLogic.CanBeat(attackCard, card, trumpSuit) {
					defenderCanBeat = true
					break
				}
			}
			if defenderCanBeat {
				break
			}
		}
	}
	return defenderCanBeat
}
