package play

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/telemetry"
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
			telemetry.Protect(context.Background(), "turn timeout check", s.checkAllGamesForTimeout)
		}
	}
}

// checkAllGamesForTimeout starts handling of all expired turns. It does not wait for the results, so a
// slow game delays neither the others nor the next check.
func (s *Service) checkAllGamesForTimeout() {
	ctx := context.Background() // each query has its own time limit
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
			ctx, span := telemetry.StartSpan(context.Background(), "turn timeout")
			defer span.End()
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

// handleTurnTimeout ends the turn of an absent player: the defender picks up the cards, for the attacker
// the lowest card is played, or the selected ones, and after a defence
// the round ends. The caller must hold the game lock.
func (s *Service) handleTurnTimeout(ctx context.Context, gameID string, gameState *db.GameModel) {
	absentID := gameState.CurrentPlayerID
	gs := s.inMemory(gameID)
	if gs.missedTurnCount(absentID)+1 >= maxMissedTurns {
		s.finishAbandonedGame(ctx, gameState, gs)
		return
	}

	st := rulesState(gameState)
	missed := turnMissedMessage{Type: "turn_missed", GameID: gameID, Action: missedPickup, Cards: []string{}}
	var err error
	if st.Phase == gameLogic.PhaseAttack {
		err = st.AttackOnTimeout()
		missed.Action = missedEndRound
		for _, card := range slices.Sorted(maps.Keys(st.Table)) {
			if _, before := gameState.TableCards[card]; !before {
				missed.Action = missedAttack
				missed.Cards = append(missed.Cards, card)
			}
		}
	} else {
		err = st.Pickup(absentID)
	}
	var finished bool
	if err == nil {
		finished, err = s.saveMove(ctx, gameState, st)
	}
	if err != nil {
		util.LogErrorContext(ctx, "Error ending an expired turn", err, "game_id", gameID, "phase", gameState.Phase)
		return
	}
	if !finished {
		gs.recordMissedTurn(absentID)
	}
	s.broadcastState(ctx, gameState)
	if !finished {
		s.conns.Send(ctx, absentID, missed)
	}
}

// What was done for a player who has run out of time.
const (
	missedAttack   = "attack"    // the cards were played
	missedEndRound = "end_round" // nothing was thrown in, the round is over
	missedPickup   = "pickup"    // the cards on the table were picked up
)

// turnMissedMessage tells a player what was done for them. It follows the game_state with the result.
type turnMissedMessage struct {
	Type   string   `json:"type"`
	GameID string   `json:"game_id"`
	Action string   `json:"action"`
	Cards  []string `json:"cards"`
}

// finishAbandonedGame ends the game when the current player has missed too many turns in a row.
// The absent player loses. If the opponent has been away for as long, nobody has won: it is a draw.
func (s *Service) finishAbandonedGame(ctx context.Context, gameState *db.GameModel, gs *GameState) {
	absentID := gameState.CurrentPlayerID
	bothAbsent := true
	for _, p := range gameState.Players {
		if p.ID != absentID && gs.missedTurnCount(p.ID) < maxMissedTurns-1 {
			bothAbsent = false
		}
	}

	util.LogInfoContext(ctx, "Game abandoned", "game_id", gameState.ID, "absent_player", absentID, "both_absent", bothAbsent)
	loserID := absentID
	if bothAbsent {
		loserID = ""
	}
	if err := s.finishGame(ctx, gameState, loserID, reasonMissedTurns); err != nil {
		util.LogErrorContext(ctx, "Error saving an abandoned game", err, "game_id", gameState.ID, "loser_id", loserID)
		return
	}
	s.broadcastState(ctx, gameState)
}
