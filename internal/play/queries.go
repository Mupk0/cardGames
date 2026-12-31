package play

import (
	"context"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/util"
)

// RequestState sends the state of an unfinished game to one of its players, or an error. Without a game ID it does nothing.
func (s *Service) RequestState(ctx context.Context, playerID string, gameID string) {
	if gameID == "" {
		return
	}
	unlock := s.lockGame(gameID)
	defer unlock()
	gameState, err := s.loadGame(ctx, gameID)
	if err != nil {
		util.LogWarnContext(ctx, "Could not load the requested game", "error", err, "player_id", playerID, "game_id", gameID)
		s.conns.SendError(ctx, playerID, apperr.New(apperr.GameNotFound, "Game not found"))
		return
	}
	if gameState.Finished {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.GameFinished, "Cannot reconnect to finished game"))
		util.LogWarnContext(ctx, "Player tried to get state for finished game", "player_id", playerID, "game_id", gameID)
		return
	}
	s.sendState(ctx, playerID, gameState, s.table(ctx, gameState))
	s.scheduleBot(gameState)
}

// SendActiveGame sends the active game ID for the current player via WebSocket.
func (s *Service) SendActiveGame(ctx context.Context, playerID string) {
	gameID, err := s.ActiveGame(ctx, playerID)
	if err != nil {
		util.LogErrorContext(ctx, "Error finding the active game", err, "player_id", playerID)
		s.conns.SendError(ctx, playerID, err)
		return
	}

	s.conns.Send(ctx, playerID, message.ActiveGame{Type: message.TypeActiveGame, Data: message.ActiveGameData{GameID: gameID}})
}

// SendState loads the game and sends it to a player. The caller must not hold the game lock.
func (s *Service) SendState(ctx context.Context, playerID, gameID string) {
	unlock := s.lockGame(gameID)
	defer unlock()
	gameState, err := s.loadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading game for broadcast", err, "player_id", playerID, "game_id", gameID)
		return
	}
	s.sendState(ctx, playerID, gameState, s.table(ctx, gameState))
	s.scheduleBot(gameState)
}

// sendState sends the current game state to a specific player.
// gameState must be exactly what is stored in the database: just loaded, or just saved with
// saveMove or finishGame and not changed since. table is made from it, once for all the receivers.
//
// The caller must hold the game lock, otherwise an older state may arrive after a newer one.
func (s *Service) sendState(ctx context.Context, playerID string, gameState *game, table games.Table) {
	// Check for context cancellation
	select {
	case <-ctx.Done():
		util.LogDebugContext(ctx, "Context cancelled, skipping broadcast", "player_id", playerID, "game_id", gameState.ID)
		return
	default:
	}

	if !gameState.has(playerID) {
		return
	}
	if !gameState.Finished { // the in-memory state of a finished game is gone
		table.MissedTurns = s.inMemory(gameState.ID).missedTurnCount(playerID)
	}
	s.conns.Send(ctx, playerID, gameState.position.View(playerID, table))
}

// table describes what all games have in common.
func (s *Service) table(ctx context.Context, g *game) games.Table {
	table := games.Table{
		GameID: g.ID, CurrentPlayer: g.CurrentPlayerID, Finished: g.Finished, LoserID: g.WinnerID, FinishReason: g.FinishReason,
		ElapsedTime: secondsSince(g.StartTime), TurnTimeout: int(s.turnTimeout.Seconds()), MaxMissedTurns: maxMissedTurns,
	}
	if g.CurrentPlayerID != "" {
		table.TurnTimeout = int(s.turnLimit(g).Seconds())
		table.TurnElapsedTime = secondsSince(g.TurnStartTime)
	}
	for _, id := range g.PlayerIDs {
		player := s.player(ctx, id, g.Kind)
		player.Offline = !g.Finished && s.inMemory(g.ID).isAway(id)
		table.Players = append(table.Players, player)
	}
	return table
}

func (s *Service) player(ctx context.Context, id, kind string) message.Player {
	if id == db.BotID {
		return message.Player{ID: id, Username: "Bot", Bot: true}
	}
	return message.Player{ID: id, Username: s.players.Username(ctx, id), Rating: s.players.Rating(ctx, id, kind)}
}

// secondsSince returns 0 if the time is not set or in the future.
func secondsSince(start time.Time) int {
	if start.IsZero() {
		return 0
	}
	return max(0, int(time.Since(start).Seconds()))
}
