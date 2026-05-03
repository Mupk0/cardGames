package ws

import (
	"context"
	"fmt"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gameLogic "github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/util"
)

const (
	// MinHandSize is the minimum number of cards each player should have after drawing from deck
	MinHandSize = 5
)

// handlePlayCard processes a card play action in Durak game.
// Durak rules:
// - Attacker plays a card
// - Defender must beat it (higher same suit OR any trump)
// - If defender can't beat, they take all cards (pickup)
// - If defender beats, attacker can add more cards (same rank as any on table)
// - If defender beats all, cards go to discard, turn passes
// - Win condition: last player with cards loses (durak)
func handlePlayCard(ctx context.Context, playerID string, msg WebSocketMessage) {
	// Validation already done in ValidateWebSocketMessage, but extract values safely
	card, _ := msg["card"].(string)
	if card == "" {
		sendErrorToPlayer(ctx, playerID, "Invalid card: card field is required")
		return
	}

	// Find which game this player is in
	gameState, gameID := findPlayerGame(ctx, playerID)
	if gameState == nil {
		sendErrorToPlayer(ctx, playerID, "You are not in any active game")
		return
	}

	if gameState.Finished {
		sendErrorToPlayer(ctx, playerID, "Game is finished")
		return
	}

	// Verify player has the card
	player := findPlayerInGame(gameState, playerID)
	if player == nil {
		sendErrorToPlayer(ctx, playerID, "Player not found in game")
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
		sendErrorToPlayer(ctx, playerID, fmt.Sprintf("You don't have card %s", card))
		return
	}

	// Get or create game state
	gs, _ := ensureGameStateInitialized(gameID, gameState)

	// Handle based on game phase
	// Note: We don't hold gs.Lock() here because handleAttackPhase and handleDefendPhase
	// will lock/unlock as needed, and broadcastGameState also needs to lock gs
	switch gameState.Phase {
	case gameLogic.PhaseAttack:
		handleAttackPhase(ctx, playerID, card, gameState, gameID, gs)
	case gameLogic.PhaseDefend:
		handleDefendPhase(ctx, playerID, card, cardIndex, gameState, gameID, gs, msg)
	case gameLogic.PhasePickup:
		sendErrorToPlayer(ctx, playerID, "Defender must pick up cards first")
		return
	default:
		sendErrorToPlayer(ctx, playerID, "Invalid game phase")
		return
	}
}

// handleAttackPhase handles when attacker selects a card to add to pending attacks
// Cards are not committed to the board until "End Turn" is called
func handleAttackPhase(ctx context.Context, playerID, card string, gameState *db.GameModel, gameID string, gs *GameState) {
	// Check if it's attacker's turn
	if gameState.AttackerID != playerID {
		sendErrorToPlayer(ctx, playerID, "Not your turn to attack")
		return
	}

	// Lock game state for reading/writing
	gs.Lock()

	// Check if card is already in pending attacks
	for _, pendingCard := range gs.pendingAttacks {
		if pendingCard == card {
			gs.Unlock()
			sendErrorToPlayer(ctx, playerID, "Card already selected")
			return
		}
	}

	// If there are already pending or committed attack cards, check if new card matches value
	// Rule: User can select only cards with the same value (rank) as existing attack cards
	allAttackCards := make([]string, 0)
	for ac := range gs.attackCards {
		allAttackCards = append(allAttackCards, ac)
	}
	allAttackCards = append(allAttackCards, gs.pendingAttacks...)

	if len(allAttackCards) > 0 {
		newCardValue := gameLogic.GetCardValue(card)
		canAdd := false

		for _, attackCard := range allAttackCards {
			attackCardValue := gameLogic.GetCardValue(attackCard)

			// Card can be added only if it has the same value (rank) as any existing attack card
			if attackCardValue == newCardValue {
				canAdd = true
				break
			}
		}
		if !canAdd {
			gs.Unlock()
			sendErrorToPlayer(ctx, playerID, "You can only select cards with the same value (rank) as existing attack cards")
			return
		}
	}

	// Check if adding this card would exceed defender's hand size
	// Rule: Attacker cannot play more cards than defender has
	defender := findPlayerInGame(gameState, gameState.DefenderID)
	if defender != nil {
		// Count total attack cards: committed + pending + this new card
		totalAttackCards := len(gs.attackCards) + len(gs.pendingAttacks) + 1
		defenderHandSize := len(defender.Hand)
		
		if totalAttackCards > defenderHandSize {
			gs.Unlock()
			sendErrorToPlayer(ctx, playerID, fmt.Sprintf("You cannot attack with more cards than the defender has (%d cards)", defenderHandSize))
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
	if err := persistGame(ctx, gameID, gameState); err != nil {
		util.LogError("Error saving game after attack phase", err, "player_id", playerID, "game_id", gameID)
		sendErrorToPlayer(ctx, playerID, "Error saving game state")
		return
	}

	// Broadcast game state to show pending cards
	for _, p := range gameState.Players {
		broadcastGameState(ctx, p.ID, gameID)
	}
}

// handleDefendPhase handles when defender selects a card to beat an attack card
// The attack_card parameter specifies which attack card to beat
func handleDefendPhase(ctx context.Context, playerID, card string, cardIndex int, gameState *db.GameModel, gameID string, gs *GameState, msg WebSocketMessage) {
	// Check if it's defender's turn
	if gameState.DefenderID != playerID {
		sendErrorToPlayer(ctx, playerID, "Not your turn to defend")
		return
	}

	// Get attack card from message
	attackCard, _ := msg["attack_card"].(string)
	if attackCard == "" {
		sendErrorToPlayer(ctx, playerID, "You must specify which attack card to beat")
		return
	}

	// Validate attack card format
	if err := util.ValidateCard(attackCard); err != nil {
		sendErrorToPlayer(ctx, playerID, fmt.Sprintf("Invalid attack card: %v", err))
		return
	}

	// Lock game state for reading/writing
	gs.Lock()

	// Verify attack card exists and is not already defended
	defendCard, exists := gs.attackCards[attackCard]
	if !exists {
		gs.Unlock()
		sendErrorToPlayer(ctx, playerID, "Invalid attack card")
		return
	}
	if defendCard != "" {
		gs.Unlock()
		sendErrorToPlayer(ctx, playerID, "This attack card is already defended")
		return
	}

	// Check if defending card can beat attacking card
	// Derive trump suit from trump card
	trumpSuit := gameLogic.GetCardSuit(gameState.TrumpCard)
	if !gameLogic.CanBeat(attackCard, card, trumpSuit) {
		gs.Unlock()
		sendErrorToPlayer(ctx, playerID, fmt.Sprintf("Card %s cannot beat %s", card, attackCard))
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
			// Track the last defending card played
			gs.lastDefendCard = defendCard
			gs.lastDefendAttack = attackCard
		}

		// Add to discarded cards (initialize if nil)
		if gameState.DiscardedCards == nil {
			gameState.DiscardedCards = make([]string, 0)
		}
		gameState.DiscardedCards = append(gameState.DiscardedCards, cardsToDiscard...)

		// Check for draw condition: deck is empty, one player has no cards, all cards defended
		// Rule: If during the last attack (deck empty) one player has given up cards and other successfully covered, it's a draw
		deckEmpty := len(gameState.Deck) == 0
		defenderHasNoCards := player != nil && len(player.Hand) == 0

		if deckEmpty && defenderHasNoCards {
			// Check if attacker also has no cards (both players have no cards = draw)
			attacker := findPlayerInGame(gameState, gameState.AttackerID)
			attackerHasNoCards := attacker != nil && len(attacker.Hand) == 0

			if attackerHasNoCards {
				// Both players have no cards - draw
				gs.Unlock()
				declareDraw(ctx, gameState, gameID)
				return
			}
		}

		// Clear table and pass turn
		gs.attackCards = make(map[string]string)
		gs.pendingAttacks = make([]string, 0)        // Clear any pending attacks
		gameState.PendingAttacks = make([]string, 0) // Sync to database model
		gameState.Phase = gameLogic.PhaseAttack
		gameState.CurrentRound++

		// Move to next attacker/defender
		nextAttackerIdx := findPlayerIndex(gameState, gameState.DefenderID)
		if nextAttackerIdx == -1 {
			gs.Unlock()
			util.LogWarn("Defender not found in players list", "game_id", gameID, "defender_id", gameState.DefenderID)
			return
		}
		nextDefenderIdx := (nextAttackerIdx + 1) % len(gameState.Players)
		gameState.AttackerID = gameState.Players[nextAttackerIdx].ID
		gameState.DefenderID = gameState.Players[nextDefenderIdx].ID
		gameState.CurrentPlayerID = gameState.AttackerID
		gameState.TurnStartTime = time.Now().UTC() // Reset turn start time for new attacker

		util.LogInfo("All cards defended", "game_id", gameID, "cards_discarded", len(cardsToDiscard), "total_discarded", len(gameState.DiscardedCards))
	}

	// Unlock before dealing cards and saving (dealCardsToPlayers modifies gameState, not gs)
	gs.Unlock()

	// Deal cards from deck to players after turn ends (if all cards were defended)
	if allDefended {
		dealCardsToPlayers(gameState)
	}

	// Save game state
	if err := persistGame(ctx, gameID, gameState); err != nil {
		util.LogError("Error saving game after defend phase", err, "player_id", playerID, "game_id", gameID)
		sendErrorToPlayer(ctx, playerID, "Error saving game state")
		return
	}

	// Check win condition
	if player != nil && len(player.Hand) == 0 {
		checkDurakWinCondition(ctx, gameState, gameID)
		return
	}

	// Broadcast game state
	for _, p := range gameState.Players {
		broadcastGameState(ctx, p.ID, gameID)
	}
}

// handlePickup handles when defender picks up all cards (can't defend)
func handlePickup(ctx context.Context, playerID string) {
	gameState, gameID := findPlayerGame(ctx, playerID)
	if gameState == nil {
		sendErrorToPlayer(ctx, playerID, "You are not in any active game")
		return
	}

	if gameState.Finished {
		sendErrorToPlayer(ctx, playerID, "Game is finished")
		return
	}

	// Check if it's defender's turn
	if gameState.DefenderID != playerID {
		sendErrorToPlayer(ctx, playerID, "Only defender can pick up cards")
		return
	}

	// Defender can pick up cards during defend or pickup phase
	if gameState.Phase != gameLogic.PhaseDefend && gameState.Phase != gameLogic.PhasePickup {
		sendErrorToPlayer(ctx, playerID, "Cannot pick up - not in defend or pickup phase")
		return
	}

	// Get game state
	gameStates.Lock()
	gs, exists := gameStates.states[gameID]
	gameStates.Unlock()

	if !exists || len(gs.attackCards) == 0 {
		sendErrorToPlayer(ctx, playerID, "No cards to pick up")
		return
	}

	gs.Lock()
	// Add all attack cards (and any defense cards that were already played) to defender's hand
	defender := findPlayerInGame(gameState, playerID)
	cardsPickedUp := 0
	for attackCard, defendCard := range gs.attackCards {
		if defender != nil {
			// Add attack card to defender's hand
			defender.Hand = append(defender.Hand, attackCard)
			cardsPickedUp++
			// If there's a defense card already played, add it back to defender's hand too
			if defendCard != "" {
				defender.Hand = append(defender.Hand, defendCard)
				cardsPickedUp++
			}
		}
	}
	// Clear table and pending attacks
	gs.attackCards = make(map[string]string)
	gs.pendingAttacks = make([]string, 0)
	gs.lastDefendCard = ""   // Clear last defend card
	gs.lastDefendAttack = "" // Clear last defend attack
	gs.Unlock()
	gameState.PendingAttacks = make([]string, 0) // Sync to database model

	if defender != nil {
		util.LogInfo("Defender picked up cards", "player_id", playerID, "game_id", gameID, "cards_picked_up", cardsPickedUp, "hand_size", len(defender.Hand))
	}

	// When defender picks up cards, roles don't change - defender stays as defender, attacker stays as attacker
	gameState.Phase = "attack"
	gameState.CurrentRound++
	// Keep the same attacker and defender - don't swap roles
	gameState.CurrentPlayerID = gameState.AttackerID
	gameState.TurnStartTime = time.Now().UTC() // Reset turn start time for attacker

	// Deal cards from deck to players after turn ends
	dealCardsToPlayers(gameState)

	if err := persistGame(ctx, gameID, gameState); err != nil {
		util.LogError("Error saving game after pickup", err, "player_id", playerID, "game_id", gameID)
		return
	}

	// Check win condition
	checkDurakWinCondition(ctx, gameState, gameID)

	// Broadcast game state
	for _, p := range gameState.Players {
		broadcastGameState(ctx, p.ID, gameID)
	}
}

// declareDraw declares a draw when deck is empty, one player has no cards, and all attacks are covered
func declareDraw(ctx context.Context, gameState *db.GameModel, gameID string) {
	util.LogInfo("Draw declared: deck empty, one player has no cards, all attacks covered", "game_id", gameID)

	gameState.Finished = true
	gameState.WinnerID = "" // Empty winner ID indicates a draw
	gameState.CurrentPlayerID = ""
	gameState.AttackerID = ""
	gameState.DefenderID = ""
	gameState.Phase = gameLogic.PhaseFinished

	if err := persistGame(ctx, gameID, gameState); err != nil {
		util.LogError("Error saving draw game", err, "game_id", gameID)
		return
	}

	// No statistics update for draws (no wins or losses)

	// Clear game state from memory since game is finished
	clearGameState(gameID)

	// Broadcast final state
	for _, p := range gameState.Players {
		broadcastGameState(ctx, p.ID, gameID)
	}

	util.LogInfo("Draw game finished", "game_id", gameID)
}

// checkDurakWinCondition checks if game should end (only one player has cards left)
func checkDurakWinCondition(ctx context.Context, gameState *db.GameModel, gameID string) {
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
		gameState.Phase = gameLogic.PhaseFinished

		if err := persistGame(ctx, gameID, gameState); err != nil {
			util.LogError("Error saving finished game", err, "game_id", gameID, "loser_id", loserID)
			return
		}

		// Update statistics: loser gets a loss, others get wins
		// Note: In Durak, the "winner" is actually the loser (durak)
		updatePlayerStatistics(gameState, loserID)

		// Clear game state from memory since game is finished
		clearGameState(gameID)

		// Broadcast final state
		for _, p := range gameState.Players {
			broadcastGameState(ctx, p.ID, gameID)
		}
	}
}

// dealCardsToPlayers deals cards from the deck to all players until each has at least MinHandSize cards.
// This is called after a turn ends (when all cards are defended or when defender picks up).
// Only deals cards if the deck has cards available.
// The last card in the deck (trump card) can now be dealt to players.
func dealCardsToPlayers(gameState *db.GameModel) {
	if len(gameState.Deck) == 0 {
		util.LogDebug("Deck is empty, cannot deal cards to players")
		return
	}

	deckIndex := 0
	totalDealt := 0

	// Deal cards to each player until they have at least MinHandSize cards
	for _, player := range gameState.Players {
		// Calculate how many cards this player needs
		cardsNeeded := MinHandSize - len(player.Hand)
		if cardsNeeded <= 0 {
			// Player already has enough cards
			continue
		}

		// Deal cards from deck (including the last card which is the trump card)
		cardsDealtToPlayer := 0
		for i := 0; i < cardsNeeded && deckIndex < len(gameState.Deck); i++ {
			player.Hand = append(player.Hand, gameState.Deck[deckIndex])
			deckIndex++
			totalDealt++
			cardsDealtToPlayer++
		}

		if cardsDealtToPlayer > 0 {
			util.LogDebug("Dealt cards to player", "player_id", player.ID, "cards_dealt", cardsDealtToPlayer, "hand_size", len(player.Hand))
		}
	}

	// Update deck - remove dealt cards
	if deckIndex > 0 {
		gameState.Deck = gameState.Deck[deckIndex:]
		util.LogDebug("Dealt cards to players", "total_dealt", totalDealt, "remaining_in_deck", len(gameState.Deck))
	}
}
