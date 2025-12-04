package ws

import (
	"fmt"
	"log"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/game"
)

// handlePlayCardDurak processes a card play action in Durak game.
// Durak rules:
// - Attacker plays a card
// - Defender must beat it (higher same suit OR any trump)
// - If defender can't beat, they take all cards (pickup)
// - If defender beats, attacker can add more cards (same rank as any on table)
// - If defender beats all, cards go to discard, turn passes
// - Win condition: last player with cards loses (durak)
func handlePlayCardDurak(playerID string, msg WebSocketMessage) {
	card, _ := msg["card"].(string)
	if card == "" {
		sendErrorToPlayer(playerID, "Invalid card")
		return
	}

	// Find which game this player is in
	gameState, gameID := findPlayerGame(playerID)
	if gameState == nil {
		sendErrorToPlayer(playerID, "You are not in any active game")
		return
	}

	if gameState.Finished {
		sendErrorToPlayer(playerID, "Game is finished")
		return
	}

	// Verify player has the card
	player := findPlayerInGame(gameState, playerID)
	if player == nil {
		sendErrorToPlayer(playerID, "Player not found in game")
		return
	}

	// Check if player has the card
	hasCard := false
	cardIndex := -1
	for i, c := range player.Hand {
		if c == card {
			hasCard = true
			cardIndex = i
			break
		}
	}

	if !hasCard {
		sendErrorToPlayer(playerID, fmt.Sprintf("You don't have card %s", card))
		return
	}

	// Get or create game state
	gameStates.Lock()
	gs, exists := gameStates.m[gameID]
	if !exists {
		gs = &GameState{
			attackCards:    make(map[string]string),
			pendingAttacks: make([]string, 0),
			round:          gameState.CurrentRound,
		}
		gameStates.m[gameID] = gs
	}
	gameStates.Unlock()

	// Handle based on game phase
	// Note: We don't hold gs.Lock() here because handleAttackPhase and handleDefendPhase
	// will lock/unlock as needed, and broadcastGameState also needs to lock gs
	switch gameState.Phase {
	case "attack":
		handleAttackPhase(playerID, card, gameState, gameID, gs)
	case "defend":
		handleDefendPhase(playerID, card, cardIndex, gameState, gameID, gs, msg)
	case "pickup":
		sendErrorToPlayer(playerID, "Defender must pick up cards first")
		return
	default:
		sendErrorToPlayer(playerID, "Invalid game phase")
		return
	}
}

// handleAttackPhase handles when attacker selects a card to add to pending attacks
// Cards are not committed to the board until "End Turn" is called
func handleAttackPhase(playerID, card string, gameState *db.GameModel, gameID string, gs *GameState) {
	// Check if it's attacker's turn
	if gameState.AttackerID != playerID {
		sendErrorToPlayer(playerID, "Not your turn to attack")
		return
	}

	// Lock game state for reading/writing
	gs.Lock()

	// Check if card is already in pending attacks
	for _, pendingCard := range gs.pendingAttacks {
		if pendingCard == card {
			gs.Unlock()
			sendErrorToPlayer(playerID, "Card already selected")
			return
		}
	}

	// If there are already pending or committed attack cards, check if new card matches suit OR value
	allAttackCards := make([]string, 0)
	for ac := range gs.attackCards {
		allAttackCards = append(allAttackCards, ac)
	}
	allAttackCards = append(allAttackCards, gs.pendingAttacks...)

	if len(allAttackCards) > 0 {
		newCardValue := game.GetCardValue(card)
		newCardSuit := game.GetCardSuit(card)
		canAdd := false
		for _, attackCard := range allAttackCards {
			attackCardValue := game.GetCardValue(attackCard)
			attackCardSuit := game.GetCardSuit(attackCard)
			// Card can be added if it matches suit OR value of any existing attack card
			if attackCardValue == newCardValue || attackCardSuit == newCardSuit {
				canAdd = true
				break
			}
		}
		if !canAdd {
			gs.Unlock()
			sendErrorToPlayer(playerID, "You can only add cards of the same suit or same value as existing attack cards")
			return
		}
	}

	// Add card to pending attacks (don't remove from hand yet)
	gs.pendingAttacks = append(gs.pendingAttacks, card)

	// Sync pending attacks to database model
	gameState.PendingAttacks = make([]string, len(gs.pendingAttacks))
	copy(gameState.PendingAttacks, gs.pendingAttacks)

	// Unlock before saving and broadcasting (broadcastGameState will lock again)
	gs.Unlock()

	// Save game state (to persist hand changes and pending attacks)
	if err := db.SaveGame(gameState); err != nil {
		log.Printf("Error saving game: %v", err)
		sendErrorToPlayer(playerID, "Error saving game state")
		return
	}

	// Broadcast game state to show pending cards
	for _, p := range gameState.Players {
		broadcastGameState(p.ID, gameID)
	}
}

// handleDefendPhase handles when defender selects a card to beat an attack card
// The attack_card parameter specifies which attack card to beat
func handleDefendPhase(playerID, card string, cardIndex int, gameState *db.GameModel, gameID string, gs *GameState, msg WebSocketMessage) {
	// Check if it's defender's turn
	if gameState.DefenderID != playerID {
		sendErrorToPlayer(playerID, "Not your turn to defend")
		return
	}

	// Get attack card from message
	attackCard, _ := msg["attack_card"].(string)
	if attackCard == "" {
		sendErrorToPlayer(playerID, "You must specify which attack card to beat")
		return
	}

	// Lock game state for reading/writing
	gs.Lock()

	// Verify attack card exists and is not already defended
	defendCard, exists := gs.attackCards[attackCard]
	if !exists {
		gs.Unlock()
		sendErrorToPlayer(playerID, "Invalid attack card")
		return
	}
	if defendCard != "" {
		gs.Unlock()
		sendErrorToPlayer(playerID, "This attack card is already defended")
		return
	}

	// Check if defending card can beat attacking card
	if !game.CanBeat(attackCard, card, gameState.TrumpSuit) {
		gs.Unlock()
		sendErrorToPlayer(playerID, fmt.Sprintf("Card %s cannot beat %s", card, attackCard))
		return
	}

	// Remove card from hand
	player := findPlayerInGame(gameState, playerID)
	if player != nil {
		player.Hand = append(player.Hand[:cardIndex], player.Hand[cardIndex+1:]...)
	}

	// Mark attack card as defended
	gs.attackCards[attackCard] = card

	// Check if all attack cards are defended
	allDefended := true
	for _, dc := range gs.attackCards {
		if dc == "" {
			allDefended = false
			break
		}
	}

	if allDefended {
		// All cards defended - add all cards to discarded pile
		// Collect all attack and defense cards to discard
		cardsToDiscard := make([]string, 0, len(gs.attackCards)*2)
		for attackCard, defendCard := range gs.attackCards {
			cardsToDiscard = append(cardsToDiscard, attackCard)
			if defendCard != "" {
				cardsToDiscard = append(cardsToDiscard, defendCard)
			}
		}

		// Add to discarded cards (initialize if nil)
		if gameState.DiscardedCards == nil {
			gameState.DiscardedCards = make([]string, 0)
		}
		gameState.DiscardedCards = append(gameState.DiscardedCards, cardsToDiscard...)

		// Clear table and pass turn
		gs.attackCards = make(map[string]string)
		gs.pendingAttacks = make([]string, 0)        // Clear any pending attacks
		gameState.PendingAttacks = make([]string, 0) // Sync to database model
		gameState.Phase = "attack"
		gameState.CurrentRound++

		// Move to next attacker/defender
		nextAttackerIdx := findPlayerIndex(gameState, gameState.DefenderID)
		if nextAttackerIdx == -1 {
			gs.Unlock()
			log.Printf("Defender not found in players list")
			return
		}
		nextDefenderIdx := (nextAttackerIdx + 1) % len(gameState.Players)
		gameState.AttackerID = gameState.Players[nextAttackerIdx].ID
		gameState.DefenderID = gameState.Players[nextDefenderIdx].ID
		gameState.CurrentPlayerID = gameState.AttackerID

		log.Printf("All cards defended - added %d cards to discard pile (total discarded: %d)", len(cardsToDiscard), len(gameState.DiscardedCards))
	}

	// Unlock before saving and broadcasting (broadcastGameState will lock again)
	gs.Unlock()

	// Save game state
	if err := db.SaveGame(gameState); err != nil {
		log.Printf("Error saving game: %v", err)
		sendErrorToPlayer(playerID, "Error saving game state")
		return
	}

	// Check win condition
	if player != nil && len(player.Hand) == 0 {
		checkDurakWinCondition(gameState, gameID)
		return
	}

	// Broadcast game state
	for _, p := range gameState.Players {
		broadcastGameState(p.ID, gameID)
	}
}

// handlePickup handles when defender picks up all cards (can't defend)
func handlePickup(playerID string) {
	gameState, gameID := findPlayerGame(playerID)
	if gameState == nil {
		sendErrorToPlayer(playerID, "You are not in any active game")
		return
	}

	if gameState.Finished {
		sendErrorToPlayer(playerID, "Game is finished")
		return
	}

	// Check if it's defender's turn and phase is pickup
	if gameState.DefenderID != playerID {
		sendErrorToPlayer(playerID, "Only defender can pick up cards")
		return
	}

	if gameState.Phase != "pickup" {
		sendErrorToPlayer(playerID, "Cannot pick up - not in pickup phase")
		return
	}

	// Get game state
	gameStates.Lock()
	gs, exists := gameStates.m[gameID]
	gameStates.Unlock()

	if !exists || len(gs.attackCards) == 0 {
		sendErrorToPlayer(playerID, "No cards to pick up")
		return
	}

	gs.Lock()
	// Add all attack cards to defender's hand
	defender := findPlayerInGame(gameState, playerID)
	for attackCard := range gs.attackCards {
		if defender != nil {
			defender.Hand = append(defender.Hand, attackCard)
		}
	}
	// Clear table and pending attacks
	gs.attackCards = make(map[string]string)
	gs.pendingAttacks = make([]string, 0)
	gs.Unlock()
	gameState.PendingAttacks = make([]string, 0) // Sync to database model

	// Move to next attacker/defender
	gameState.Phase = "attack"
	gameState.CurrentRound++

	nextAttackerIdx := findPlayerIndex(gameState, gameState.DefenderID)
	if nextAttackerIdx == -1 {
		log.Printf("Defender not found in players list")
		return
	}
	nextDefenderIdx := (nextAttackerIdx + 1) % len(gameState.Players)
	gameState.AttackerID = gameState.Players[nextAttackerIdx].ID
	gameState.DefenderID = gameState.Players[nextDefenderIdx].ID
	gameState.CurrentPlayerID = gameState.AttackerID

	if err := db.SaveGame(gameState); err != nil {
		log.Printf("Error saving game after pickup: %v", err)
		return
	}

	// Check win condition
	checkDurakWinCondition(gameState, gameID)

	// Broadcast game state
	for _, p := range gameState.Players {
		broadcastGameState(p.ID, gameID)
	}
}

// checkDurakWinCondition checks if game should end (only one player has cards left)
func checkDurakWinCondition(gameState *db.GameModel, gameID string) {
	playersWithCards := 0
	var loserID string

	for _, p := range gameState.Players {
		if len(p.Hand) > 0 {
			playersWithCards++
			loserID = p.ID
		}
	}

	// If only one player has cards, they lose (are the durak)
	if playersWithCards == 1 {
		gameState.Finished = true
		gameState.WinnerID = loserID // In Durak, "winner" is actually the loser (durak)
		gameState.CurrentPlayerID = ""
		gameState.AttackerID = ""
		gameState.DefenderID = ""
		gameState.Phase = "finished"

		if err := db.SaveGame(gameState); err != nil {
			log.Printf("Error saving finished game: %v", err)
			return
		}

		// Update statistics: loser gets a loss, others get wins
		// Note: In Durak, the "winner" is actually the loser (durak)
		// So we need to update stats differently
		for _, p := range gameState.Players {
			if p.ID == loserID {
				// Loser gets a loss
				userID, err := auth.GetUserIDFromPlayerID(db.Conn, p.ID)
				if err == nil {
					auth.IncrementLoss(db.Conn, userID)
				}
			} else {
				// Others get wins
				userID, err := auth.GetUserIDFromPlayerID(db.Conn, p.ID)
				if err == nil {
					auth.IncrementWin(db.Conn, userID)
				}
			}
		}

		// Broadcast final state
		for _, p := range gameState.Players {
			broadcastGameState(p.ID, gameID)
		}
	}
}
