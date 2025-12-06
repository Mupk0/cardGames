package ws

import (
	"log"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gameLogic "github.com/example/cardgame-backend/internal/game"
)

// handleEndTurn commits the attacker's pending cards to the board and switches to defend phase
func handleEndTurn(playerID string) {
	log.Printf("handleEndTurn called for player %s", playerID)
	// Find which game this player is in
	gameState, gameID := findPlayerGame(playerID)
	if gameState == nil {
		log.Printf("handleEndTurn: Player %s not in any active game", playerID)
		sendErrorToPlayer(playerID, "You are not in any active game")
		return
	}
	log.Printf("handleEndTurn: Found game %s for player %s", gameID, playerID)

	if gameState.Finished {
		sendErrorToPlayer(playerID, "Game is finished")
		return
	}

	// Check if it's attacker's turn
	if gameState.AttackerID != playerID {
		log.Printf("handleEndTurn: Player %s is not the attacker (attacker is %s)", playerID, gameState.AttackerID)
		sendErrorToPlayer(playerID, "Not your turn to end")
		return
	}

	if gameState.Phase != gameLogic.PhaseAttack {
		log.Printf("handleEndTurn: Game phase is '%s', not 'attack'", gameState.Phase)
		sendErrorToPlayer(playerID, "You can only end turn during attack phase")
		return
	}

	// Get game state - ensure it exists and is properly initialized
	gs, isNew := ensureGameStateInitialized(gameID, gameState)
	if isNew {
		log.Printf("Warning: Game state was missing for game %s, initialized it", gameID)
	}

	// Lock game state for modifications
	gs.Lock()

	// Check if there are pending attacks
	if len(gs.pendingAttacks) == 0 {
		gs.Unlock()
		log.Printf("handleEndTurn: No pending attacks for player %s", playerID)
		sendErrorToPlayer(playerID, "No cards selected to attack with")
		return
	}
	log.Printf("handleEndTurn: Player %s has %d pending attack(s)", playerID, len(gs.pendingAttacks))

	// Verify player has all pending cards in hand
	player := findPlayerInGame(gameState, playerID)
	if player == nil {
		gs.Unlock()
		sendErrorToPlayer(playerID, "Player not found in game")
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
			log.Printf("Warning: Player %s doesn't have card %s in hand", playerID, card)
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
	log.Printf("End turn: Switched to defend phase, current player is now defender %s", gameState.DefenderID)

	// If defender can't defend, switch to pickup phase
	if !canDefend {
		gameState.Phase = gameLogic.PhasePickup
	}

	// Save game state
	if err := db.SaveGame(gameState); err != nil {
		log.Printf("Error saving game: %v", err)
		sendErrorToPlayer(playerID, "Error saving game state")
		return
	}

	// Check win condition: if player has no cards, they win (not durak)
	if len(player.Hand) == 0 {
		checkDurakWinCondition(gameState, gameID)
		return
	}

	// Broadcast game state
	log.Printf("handleEndTurn: Broadcasting game state to all players in game %s", gameID)
	for _, p := range gameState.Players {
		broadcastGameState(p.ID, gameID)
	}
	log.Printf("handleEndTurn: Successfully completed for player %s", playerID)
}
