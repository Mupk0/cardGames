package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
)

// Move carries out a command of a player in their active game. The rules are in the engine of the game; this
// function loads and saves the game and sends the result.
func (s *Service) Move(ctx context.Context, playerID string, command message.Move) {
	gameState, _, unlock := s.lockPlayerGame(ctx, playerID)
	if gameState == nil {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.NoActiveGame, "You are not in any active game"))
		return
	}
	defer unlock()
	if gameState.Finished {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.GameFinished, "Game is finished"))
		return
	}

	effect, err := s.applyMove(ctx, gameState, playerID, command)
	if err != nil {
		s.conns.SendError(ctx, playerID, err)
		return
	}
	if effect.Private {
		s.sendState(ctx, playerID, gameState, s.table(ctx, gameState))
		return
	}
	s.broadcastState(ctx, gameState)
}

// applyMove carries out and saves a command of a player or the bot. The returned error is for the player. The
// caller must hold the game lock, and send the state after success.
func (s *Service) applyMove(ctx context.Context, gameState *game, playerID string, command message.Move) (games.Effect, error) {
	gameID, action := gameState.ID, command.Type()
	effect, err := gameState.position.Move(playerID, command)
	if err != nil {
		util.LogDebugContext(ctx, "Move rejected", "player_id", playerID, "game_id", gameID, "action", action, "reason", err.Error())
		return effect, err
	}
	event, err := commandEvent(playerID, command)
	finished := false
	if err == nil {
		finished, err = s.saveMove(ctx, gameState, effect, event)
	}
	if err != nil {
		if !errors.Is(err, db.ErrGameFinished) {
			util.LogErrorContext(ctx, "Error saving move", err, "player_id", playerID, "game_id", gameID, "action", action)
		}
		return effect, apperr.New(apperr.ServerError, "Error saving game state")
	}
	util.LogInfoContext(ctx, "Move played", "player_id", playerID, "game_id", gameID, "action", action, "next_player", gameState.CurrentPlayerID)

	if effect.Played && !finished {
		s.inMemory(gameID).recordPlayedTurn(playerID)
	}
	return effect, nil
}

// commandEvent describes a command of a player for the log of the game.
func commandEvent(playerID string, command message.Move) (db.GameEvent, error) {
	event := db.GameEvent{Action: command.Type(), PlayerID: playerID}
	details, err := json.Marshal(command)
	if err != nil {
		return db.GameEvent{}, fmt.Errorf("encode the command %s: %w", event.Action, err)
	}
	if string(details) != "{}" { // most commands have no fields
		event.Details = details
	}
	return event, nil
}

// saveMove stores a game after a move, and the event that describes the move. If the move has decided the
// game, the result is saved in the same transaction: a decided game must not stay unfinished.
func (s *Service) saveMove(ctx context.Context, g *game, effect games.Effect, event db.GameEvent) (finished bool, err error) {
	if err := g.storePosition(); err != nil {
		countSaveError(telemetry.SaveMove, err)
		return false, err
	}
	if effect.RestartTurn {
		g.TurnStartTime = time.Now().UTC()
	}
	if loserID, reason, over := g.position.Result(); over {
		return true, s.finishGame(ctx, g, loserID, reason, event)
	}
	err = s.repo.SaveGame(ctx, g.GameModel, event)
	countSaveError(telemetry.SaveMove, err)
	return false, err
}

// countSaveError counts a game that could not be saved. A game that somebody has already finished is not an error.
func countSaveError(operation string, err error) {
	if err != nil && !errors.Is(err, db.ErrGameFinished) {
		telemetry.SaveErrors.WithLabelValues(operation).Inc()
	}
}

// broadcastState is sendState for all players of the game, and for those who watch it. If it is the turn of the bot, it moves soon.
func (s *Service) broadcastState(ctx context.Context, gameState *game) {
	table := s.table(ctx, gameState)
	for _, id := range gameState.PlayerIDs {
		s.sendState(ctx, id, gameState, table)
	}
	s.sendToWatchers(ctx, gameState, table)
	s.scheduleBot(gameState)
}
