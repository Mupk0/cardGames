package play

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
)

// maxMissedTurns is how many turns in a row a player may miss before the game is considered abandoned.
const maxMissedTurns = 3

// missedTurnShare is how many times shorter a turn is for a player who has missed the last one: they have probably
// left, and the opponent should not wait as long again.
const missedTurnShare = 2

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
	gameIDs, err := s.expiredGames(ctx)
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

// expiredGames returns the games whose turn may have expired: turnExpired decides after the game is loaded.
func (s *Service) expiredGames(ctx context.Context) ([]string, error) {
	shortest := s.awayTurnTimeout
	for kind := range s.engines {
		shortest = min(shortest, s.engines.TurnTime(kind, s.turnTimeout)/missedTurnShare)
	}
	turns, err := s.repo.ListTurns(ctx, time.Now().Add(-shortest))
	if err != nil {
		return nil, err
	}
	var gameIDs []string
	for _, turn := range turns {
		if time.Since(turn.Start) >= s.turnTime(turn, false) {
			gameIDs = append(gameIDs, turn.GameID)
		}
	}
	return gameIDs, nil
}

// turnLimit is how long the current turn may take. It does not change during the turn, unless the player comes back
// or moves.
func (s *Service) turnLimit(g *game) time.Duration {
	turn := db.Turn{GameID: g.ID, Kind: g.Kind, PlayerID: g.CurrentPlayerID, Start: g.TurnStartTime}
	return s.turnTime(turn, g.position.HasNews())
}

// turnTime is turnLimit without the position. With news a player who has missed a turn gets the whole time: the client
// shows the news first, and what is left of a short turn would be too little.
func (s *Service) turnTime(turn db.Turn, news bool) time.Duration {
	limit := s.engines.TurnTime(turn.Kind, s.turnTimeout)
	gs := s.inMemory(turn.GameID)
	if !news && gs.missedTurnCount(turn.PlayerID) > 0 {
		limit /= missedTurnShare
	}
	if since := gs.awaySince(turn.PlayerID); !since.IsZero() && !turn.Start.Before(since.Add(s.awayGrace)) {
		limit = min(limit, s.awayTurnTimeout)
	}
	return limit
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
	gameState, err := s.loadGame(ctx, gameID)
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

func (s *Service) turnExpired(gameState *game) bool {
	if gameState.Finished || gameState.CurrentPlayerID == "" || gameState.TurnStartTime.IsZero() {
		return false
	}
	return time.Since(gameState.TurnStartTime) >= s.turnLimit(gameState)
}

// handleTurnTimeout ends the turn of an absent player, for whom the engine of the game moves. The caller must
// hold the game lock.
func (s *Service) handleTurnTimeout(ctx context.Context, gameID string, gameState *game) {
	absentID := gameState.CurrentPlayerID
	gs := s.inMemory(gameID)
	if gs.missedTurnCount(absentID)+1 >= maxMissedTurns {
		s.finishAbandonedGame(ctx, gameState, gs)
		return
	}

	var finished bool
	effect, missed, err := gameState.position.Timeout()
	event := db.GameEvent{Action: db.EventTimeout, PlayerID: absentID}
	if err == nil {
		event.Details, err = json.Marshal(map[string]any{"action": missed.Action, "cards": missed.Cards})
	}
	if err == nil {
		finished, err = s.saveMove(ctx, gameState, effect, event)
	}
	if err != nil {
		util.LogErrorContext(ctx, "Error ending an expired turn", err, "game_id", gameID)
		return
	}
	if !finished {
		gs.recordMissedTurn(absentID)
	}
	s.broadcastState(ctx, gameState)
	if !finished {
		missed.Type, missed.GameID = message.TypeTurnMissed, gameID
		s.conns.Send(ctx, absentID, missed)
	}
}

// finishAbandonedGame ends the game when the current player has missed too many turns in a row.
// The absent player loses. If the opponent has been away for as long, nobody has won: it is a draw.
func (s *Service) finishAbandonedGame(ctx context.Context, gameState *game, gs *GameState) {
	absentID := gameState.CurrentPlayerID
	bothAbsent := true
	for _, id := range gameState.PlayerIDs {
		if id != absentID && gs.missedTurnCount(id) < maxMissedTurns-1 {
			bothAbsent = false
		}
	}

	util.LogInfoContext(ctx, "Game abandoned", "game_id", gameState.ID, "absent_player", absentID, "both_absent", bothAbsent)
	loserID := absentID
	if bothAbsent {
		loserID = ""
	}
	event := db.GameEvent{Action: message.FinishReasonMissedTurns, PlayerID: absentID}
	if err := s.finishGame(ctx, gameState, loserID, message.FinishReasonMissedTurns, event); err != nil {
		util.LogErrorContext(ctx, "Error saving an abandoned game", err, "game_id", gameState.ID, "loser_id", loserID)
		return
	}
	s.broadcastState(ctx, gameState)
}
