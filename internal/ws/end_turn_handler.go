package ws

import (
	"log"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/game"
)

// handleEndTurn commits the attacker's pending cards to the board and switches to defend phase
func handleEndTurn(playerID string, msg wsMsg) {
	// Find which game this player is in
	gmobj, gameID := findPlayerGame(playerID)
	if gmobj == nil {
		sendErrorToPlayer(playerID, "You are not in any active game")
		return
	}

	if gmobj.Finished {
		sendErrorToPlayer(playerID, "Game is finished")
		return
	}

	// Check if it's attacker's turn
	if gmobj.AttackerID != playerID {
		sendErrorToPlayer(playerID, "Not your turn to end")
		return
	}

	if gmobj.Phase != "attack" {
		sendErrorToPlayer(playerID, "You can only end turn during attack phase")
		return
	}

	// Get game state
	gameStates.Lock()
	gs, exists := gameStates.m[gameID]
	gameStates.Unlock()

	if !exists {
		sendErrorToPlayer(playerID, "Game state not found")
		return
	}

	gs.Lock()
	defer gs.Unlock()

	// Check if there are pending attacks
	if len(gs.pendingAttacks) == 0 {
		sendErrorToPlayer(playerID, "No cards selected to attack with")
		return
	}

	// Verify player has all pending cards in hand
	player := findPlayerInGame(gmobj, playerID)
	if player == nil {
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
	gmobj.PendingAttacks = make([]string, 0) // Sync to database model

	// Save game state
	if err := db.SaveGame(gmobj); err != nil {
		log.Printf("Error saving game: %v", err)
		sendErrorToPlayer(playerID, "Error saving game state")
		return
	}

	// Switch to defend phase - defender must defend now
	gmobj.Phase = "defend"
	gmobj.CurrentPlayerID = gmobj.DefenderID
	log.Printf("End turn: Switched to defend phase, current player is now defender %s", gmobj.DefenderID)

	// Check if defender can defend any attack card
	defender := findPlayerInGame(gmobj, gmobj.DefenderID)
	canDefend := false
	if defender != nil {
		for attackCard := range gs.attackCards {
			for _, card := range defender.Hand {
				if game.CanBeat(attackCard, card, gmobj.TrumpSuit) {
					canDefend = true
					break
				}
			}
			if canDefend {
				break
			}
		}
	}

	// If defender can't defend, switch to pickup phase
	if !canDefend {
		gmobj.Phase = "pickup"
	}

	if err := db.SaveGame(gmobj); err != nil {
		log.Printf("Error saving game: %v", err)
		return
	}

	// Check win condition: if player has no cards, they win (not durak)
	if len(player.Hand) == 0 {
		checkDurakWinCondition(gmobj, gameID)
		return
	}

	// Broadcast game state
	for _, p := range gmobj.Players {
		broadcastGameState(p.ID, gameID)
	}
}

