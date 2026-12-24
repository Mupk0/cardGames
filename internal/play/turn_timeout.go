package play

import (
	"context"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/util"
)

// maxMissedTurns is how many turns in a row a player may miss before the game is considered abandoned.
const maxMissedTurns = 3

// StartTurnTimeoutChecker starts a background goroutine that periodically checks for turn timeouts
func (s *Service) StartTurnTimeoutChecker() {
	s.timeoutCheckerOnce.Do(func() {
		s.tasks.Go(s.runTurnTimeoutChecker)
		util.LogInfo("Turn timeout checker started")
	})
}

// runTurnTimeoutChecker periodically checks all active games for turn timeouts
func (s *Service) runTurnTimeoutChecker() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.tasks.Context().Done():
			util.LogInfo("Turn timeout checker stopped")
			return
		case <-ticker.C:
			s.checkAllGamesForTimeout()
		}
	}
}

// checkAllGamesForTimeout starts handling of all expired turns. It does not wait for the results, so a
// slow game delays neither the others nor the next check.
func (s *Service) checkAllGamesForTimeout() {
	ctx, cancel := db.WithTimeout()
	defer cancel()

	gameIDs, err := s.repo.GetExpiredGames(ctx, time.Now().Add(-s.turnTimeout))
	if err != nil {
		util.LogWarnContext(ctx, "Error getting expired games for timeout check", "error", err)
		return
	}

	for _, gameID := range gameIDs {
		select {
		case <-s.tasks.Context().Done():
			return
		case s.timeoutSlots <- struct{}{}:
		}
		s.tasks.Go(func() {
			defer func() { <-s.timeoutSlots }()
			ctx, cancel := db.WithTimeout()
			defer cancel()
			s.checkGameTimeout(ctx, gameID)
		})
	}
}

// checkGameTimeout ends the current turn if its time is up.
func (s *Service) checkGameTimeout(ctx context.Context, gameID string) {
	// Do not wait for an action in progress: it may be the missing move. If the turn is still expired,
	// the next check will handle it.
	unlock, ok := s.tryLockGame(gameID)
	if !ok {
		return
	}
	defer unlock()

	// The player may have moved before the lock was taken.
	gameState, err := s.repo.LoadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading game for timeout handling", err, "game_id", gameID)
		return
	}
	if !s.turnExpired(gameState) {
		return
	}
	util.LogInfoContext(ctx, "Turn timeout detected", "game_id", gameID, "current_player", gameState.CurrentPlayerID, "turn_start", gameState.TurnStartTime)
	s.handleTurnTimeout(ctx, gameID, gameState)
}

func (s *Service) turnExpired(gameState *db.GameModel) bool {
	if gameState.Finished || gameState.CurrentPlayerID == "" || gameState.TurnStartTime.IsZero() {
		return false
	}
	return time.Since(gameState.TurnStartTime) >= s.turnTimeout
}

// handleTurnTimeout handles the timeout based on the current phase and player role.
// The caller must hold the game lock.
func (s *Service) handleTurnTimeout(ctx context.Context, gameID string, gameState *db.GameModel) {
	currentPlayerID := gameState.CurrentPlayerID

	gs, _ := s.ensureGameStateInitialized(gameID, gameState)
	if gs.missedTurnCount(currentPlayerID)+1 >= maxMissedTurns {
		s.finishAbandonedGame(ctx, gameID, gameState, gs)
		return
	}

	// Handle based on phase
	switch gameState.Phase {
	case gameLogic.PhaseDefend, gameLogic.PhasePickup:
		// Defender timeout - auto pickup cards
		if gameState.DefenderID == currentPlayerID {
			util.LogInfoContext(ctx, "Defender timeout - auto pickup", "game_id", gameID, "defender", currentPlayerID)
			s.handleDefenderTimeout(ctx, gameID, gameState, gs)
		}
	case gameLogic.PhaseAttack:
		// Attacker timeout - skip turn, switch attacker
		if gameState.AttackerID == currentPlayerID {
			util.LogInfoContext(ctx, "Attacker timeout - skip turn", "game_id", gameID, "attacker", currentPlayerID)
			s.handleAttackerTimeout(ctx, gameID, gameState, gs)
		}
	}
}

// finishAbandonedGame ends the game when the current player has missed too many turns in a row.
// The absent player loses. If the opponent has been away for as long, nobody has won: it is a draw.
func (s *Service) finishAbandonedGame(ctx context.Context, gameID string, gameState *db.GameModel, gs *GameState) {
	absentID := gameState.CurrentPlayerID
	bothAbsent := true
	for _, p := range gameState.Players {
		if p.ID != absentID && gs.missedTurnCount(p.ID) < maxMissedTurns-1 {
			bothAbsent = false
		}
	}

	util.LogInfoContext(ctx, "Game abandoned", "game_id", gameID, "absent_player", absentID, "both_absent", bothAbsent)
	if bothAbsent {
		s.declareDraw(ctx, gameState, gameID)
		return
	}
	s.declareLoser(ctx, gameState, gameID, absentID)
}

// handleDefenderTimeout automatically picks up cards for the defender
func (s *Service) handleDefenderTimeout(ctx context.Context, gameID string, gameState *db.GameModel, gs *GameState) {
	// Check if there are cards to pick up
	if len(gs.attackCards) == 0 {
		util.LogWarnContext(ctx, "No cards to pick up on defender timeout", "game_id", gameID)
		return
	}

	// Add all attack cards (and any defense cards) to defender's hand
	defender := findPlayerInGame(gameState, gameState.DefenderID)
	if defender == nil {
		util.LogWarnContext(ctx, "Defender not found for timeout pickup", "game_id", gameID, "defender_id", gameState.DefenderID)
		return
	}

	cardsPickedUp := 0
	for attackCard, defendCard := range gs.attackCards {
		// Add attack card to defender's hand
		defender.Hand = append(defender.Hand, attackCard)
		cardsPickedUp++
		// If there's a defense card already played, add it back to defender's hand too
		if defendCard != "" {
			defender.Hand = append(defender.Hand, defendCard)
			cardsPickedUp++
		}
	}

	// Clear table and pending attacks
	gs.Lock()
	gs.attackCards = make(map[string]string)
	gs.pendingAttacks = make([]string, 0)
	gs.lastDefendCard = ""   // Clear last defend card
	gs.lastDefendAttack = "" // Clear last defend attack
	gs.Unlock()

	gameState.PendingAttacks = make([]string, 0)

	// Ensure defender's hand is properly synced in gameState before dealing cards
	// defender is already a pointer to gameState.Players[defenderIndex], so the hand is already updated
	// But we need to ensure the gameState reflects the updated hand for dealCardsToPlayers
	// Find the defender in gameState.Players and ensure hand is synced
	defenderIdx := findPlayerIndex(gameState, gameState.DefenderID)
	if defenderIdx >= 0 && defenderIdx < len(gameState.Players) {
		// The defender pointer already points to gameState.Players[defenderIdx], so it's already synced
		// But let's make sure by explicitly syncing it
		gameState.Players[defenderIdx].Hand = defender.Hand
	}

	util.LogInfoContext(ctx, "Defender auto-picked up cards due to timeout", "game_id", gameID, "defender", gameState.DefenderID, "cards_picked_up", cardsPickedUp, "defender_hand_size", len(defender.Hand))

	// When defender picks up cards, roles don't change - defender stays as defender, attacker stays as attacker
	gameState.Phase = gameLogic.PhaseAttack
	gameState.CurrentRound++
	// Keep the same attacker and defender - don't swap roles
	gameState.CurrentPlayerID = gameState.AttackerID
	gameState.TurnStartTime = time.Now().UTC() // Reset turn start time for attacker

	// Deal cards from deck to players after turn ends
	// gameState now has the updated defender hand with picked up cards
	dealCardsToPlayers(gameState)

	// Save game state
	if err := s.persistGame(ctx, gameID, gameState); err != nil {
		util.LogErrorContext(ctx, "Error saving game after defender timeout", err, "game_id", gameID)
		return
	}
	gs.recordMissedTurn(gameState.DefenderID)

	// Check win condition
	if s.checkDurakWinCondition(ctx, gameState, gameID) {
		return
	}

	// Broadcast game state
	for _, p := range gameState.Players {
		s.sendState(ctx, p.ID, gameState)
	}
}

// handleAttackerTimeout skips the attacker's turn and switches to the next attacker
func (s *Service) handleAttackerTimeout(ctx context.Context, gameID string, gameState *db.GameModel, gs *GameState) {
	// Clear any pending attacks (attacker loses their turn)
	gs.Lock()
	gs.pendingAttacks = make([]string, 0)
	gs.Unlock()

	gameState.PendingAttacks = make([]string, 0)

	// Clear any attack cards on the board (attacker's turn is skipped)
	gs.Lock()
	gs.attackCards = make(map[string]string)
	gs.lastDefendCard = ""   // Clear last defend card
	gs.lastDefendAttack = "" // Clear last defend attack
	gs.Unlock()

	// Switch attacker/defender - defender becomes attacker
	gameState.Phase = gameLogic.PhaseAttack
	gameState.CurrentRound++

	nextAttackerIdx := findPlayerIndex(gameState, gameState.DefenderID)
	if nextAttackerIdx == -1 {
		util.LogWarnContext(ctx, "Defender not found in players list for attacker timeout", "game_id", gameID)
		return
	}
	nextDefenderIdx := (nextAttackerIdx + 1) % len(gameState.Players)

	absentAttackerID := gameState.AttackerID
	gameState.AttackerID = gameState.Players[nextAttackerIdx].ID
	gameState.DefenderID = gameState.Players[nextDefenderIdx].ID
	gameState.CurrentPlayerID = gameState.AttackerID

	gameState.TurnStartTime = time.Now().UTC() // Reset turn start time for new attacker

	// Deal cards from deck to players after turn ends
	dealCardsToPlayers(gameState)

	util.LogInfoContext(ctx, "Attacker skipped turn due to timeout", "game_id", gameID, "old_attacker", absentAttackerID)

	// Save game state
	if err := s.persistGame(ctx, gameID, gameState); err != nil {
		util.LogErrorContext(ctx, "Error saving game after attacker timeout", err, "game_id", gameID)
		return
	}
	gs.recordMissedTurn(absentAttackerID)

	// Check win condition
	if s.checkDurakWinCondition(ctx, gameState, gameID) {
		return
	}

	// Broadcast game state
	for _, p := range gameState.Players {
		s.sendState(ctx, p.ID, gameState)
	}
}
