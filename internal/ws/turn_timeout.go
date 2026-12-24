package ws

import (
	"context"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/util"
)

var (
	timeoutCheckerRunning bool
	timeoutCheckerMutex   sync.Mutex
)

// maxMissedTurns is how many turns in a row a player may miss before the game is considered abandoned.
const maxMissedTurns = 3

// timeoutSlots limits how many expired games are handled at once, so that players' actions always have
// free database connections (see db.ConnectionPoolMaxOpen).
var timeoutSlots = make(chan struct{}, 8)

// StartTurnTimeoutChecker starts a background goroutine that periodically checks for turn timeouts
func StartTurnTimeoutChecker() {
	timeoutCheckerMutex.Lock()
	defer timeoutCheckerMutex.Unlock()

	if timeoutCheckerRunning {
		util.LogWarn("Turn timeout checker is already running")
		return
	}

	timeoutCheckerRunning = true
	goBackground(runTurnTimeoutChecker)
	util.LogInfo("Turn timeout checker started")
}

// runTurnTimeoutChecker periodically checks all active games for turn timeouts
func runTurnTimeoutChecker() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-appCtx.Done():
			util.LogInfo("Turn timeout checker stopped")
			return
		case <-ticker.C:
			checkAllGamesForTimeout()
		}
	}
}

// checkAllGamesForTimeout starts handling of all expired turns. It does not wait for the results, so a
// slow game delays neither the others nor the next check.
func checkAllGamesForTimeout() {
	ctx, cancel := db.WithTimeout()
	defer cancel()

	gameIDs, err := db.GetExpiredGames(ctx, time.Now().Add(-wsConfig.TurnTimeoutDuration))
	if err != nil {
		util.LogWarnContext(ctx, "Error getting expired games for timeout check", "error", err)
		return
	}

	for _, gameID := range gameIDs {
		select {
		case <-appCtx.Done():
			return
		case timeoutSlots <- struct{}{}:
		}
		goBackground(func() {
			defer func() { <-timeoutSlots }()
			ctx, cancel := db.WithTimeout()
			defer cancel()
			checkGameTimeout(ctx, gameID)
		})
	}
}

// checkGameTimeout ends the current turn if its time is up.
func checkGameTimeout(ctx context.Context, gameID string) {
	// Do not wait for an action in progress: it may be the missing move. If the turn is still expired,
	// the next check will handle it.
	unlock, ok := tryLockGame(gameID)
	if !ok {
		return
	}
	defer unlock()

	// The player may have moved before the lock was taken.
	gameState, err := db.LoadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading game for timeout handling", err, "game_id", gameID)
		return
	}
	if !turnExpired(gameState) {
		return
	}
	util.LogInfoContext(ctx, "Turn timeout detected", "game_id", gameID, "current_player", gameState.CurrentPlayerID, "turn_start", gameState.TurnStartTime)
	handleTurnTimeout(ctx, gameID, gameState)
}

func turnExpired(gameState *db.GameModel) bool {
	if gameState.Finished || gameState.CurrentPlayerID == "" || gameState.TurnStartTime.IsZero() {
		return false
	}
	return time.Since(gameState.TurnStartTime) >= wsConfig.TurnTimeoutDuration
}

// handleTurnTimeout handles the timeout based on the current phase and player role.
// The caller must hold the game lock.
func handleTurnTimeout(ctx context.Context, gameID string, gameState *db.GameModel) {
	currentPlayerID := gameState.CurrentPlayerID

	gs, _ := ensureGameStateInitialized(gameID, gameState)
	if gs.missedTurnCount(currentPlayerID)+1 >= maxMissedTurns {
		finishAbandonedGame(ctx, gameID, gameState, gs)
		return
	}

	// Handle based on phase
	switch gameState.Phase {
	case gameLogic.PhaseDefend, gameLogic.PhasePickup:
		// Defender timeout - auto pickup cards
		if gameState.DefenderID == currentPlayerID {
			util.LogInfoContext(ctx, "Defender timeout - auto pickup", "game_id", gameID, "defender", currentPlayerID)
			handleDefenderTimeout(ctx, gameID, gameState, gs)
		}
	case gameLogic.PhaseAttack:
		// Attacker timeout - skip turn, switch attacker
		if gameState.AttackerID == currentPlayerID {
			util.LogInfoContext(ctx, "Attacker timeout - skip turn", "game_id", gameID, "attacker", currentPlayerID)
			handleAttackerTimeout(ctx, gameID, gameState, gs)
		}
	}
}

// finishAbandonedGame ends the game when the current player has missed too many turns in a row.
// The absent player loses. If the opponent has been away for as long, nobody has won: it is a draw.
func finishAbandonedGame(ctx context.Context, gameID string, gameState *db.GameModel, gs *GameState) {
	absentID := gameState.CurrentPlayerID
	bothAbsent := true
	for _, p := range gameState.Players {
		if p.ID != absentID && gs.missedTurnCount(p.ID) < maxMissedTurns-1 {
			bothAbsent = false
		}
	}

	util.LogInfoContext(ctx, "Game abandoned", "game_id", gameID, "absent_player", absentID, "both_absent", bothAbsent)
	if bothAbsent {
		declareDraw(ctx, gameState, gameID)
		return
	}
	declareLoser(ctx, gameState, gameID, absentID)
}

// handleDefenderTimeout automatically picks up cards for the defender
func handleDefenderTimeout(ctx context.Context, gameID string, gameState *db.GameModel, gs *GameState) {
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
	if err := persistGame(ctx, gameID, gameState); err != nil {
		util.LogErrorContext(ctx, "Error saving game after defender timeout", err, "game_id", gameID)
		return
	}
	gs.recordMissedTurn(gameState.DefenderID)

	// Check win condition
	if checkDurakWinCondition(ctx, gameState, gameID) {
		return
	}

	// Broadcast game state
	for _, p := range gameState.Players {
		broadcastGameState(ctx, p.ID, gameState)
	}
}

// handleAttackerTimeout skips the attacker's turn and switches to the next attacker
func handleAttackerTimeout(ctx context.Context, gameID string, gameState *db.GameModel, gs *GameState) {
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
	if err := persistGame(ctx, gameID, gameState); err != nil {
		util.LogErrorContext(ctx, "Error saving game after attacker timeout", err, "game_id", gameID)
		return
	}
	gs.recordMissedTurn(absentAttackerID)

	// Check win condition
	if checkDurakWinCondition(ctx, gameState, gameID) {
		return
	}

	// Broadcast game state
	for _, p := range gameState.Players {
		broadcastGameState(ctx, p.ID, gameState)
	}
}
