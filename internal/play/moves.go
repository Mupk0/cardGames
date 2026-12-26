package play

import (
	"context"
	"errors"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/games"
	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/util"
)

// Move carries out a command of a player in their active game. The rules are in the engine of the game; this
// function loads and saves the game and sends the result.
func (s *Service) Move(ctx context.Context, playerID string, command message.Message) {
	action := command.Type()
	gameState, gameID, unlock := s.lockPlayerGame(ctx, playerID)
	if gameState == nil {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.NoActiveGame, "You are not in any active game"))
		return
	}
	defer unlock()
	if gameState.Finished {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.GameFinished, "Game is finished"))
		return
	}

	effect, err := gameState.position.Move(playerID, command)
	if err != nil {
		util.LogDebugContext(ctx, "Move rejected", "player_id", playerID, "game_id", gameID, "action", action, "reason", err.Error())
		s.conns.SendError(ctx, playerID, err)
		return
	}
	finished, err := s.saveMove(ctx, gameState, effect)
	if err != nil {
		if !errors.Is(err, db.ErrGameFinished) {
			util.LogErrorContext(ctx, "Error saving move", err, "player_id", playerID, "game_id", gameID, "action", action)
		}
		s.conns.SendError(ctx, playerID, apperr.New(apperr.ServerError, "Error saving game state"))
		return
	}
	util.LogInfoContext(ctx, "Move played", "player_id", playerID, "game_id", gameID, "action", action, "next_player", gameState.CurrentPlayerID)

	if effect.Played && !finished {
		s.inMemory(gameID).recordPlayedTurn(playerID)
	}
	s.broadcastState(ctx, gameState)
}

// saveMove stores a game after a move. If the move has decided the game, the result is saved in the same
// transaction: a decided game must not stay unfinished.
func (s *Service) saveMove(ctx context.Context, g *game, effect games.Effect) (finished bool, err error) {
	if err := g.storePosition(); err != nil {
		return false, err
	}
	if effect.RestartTurn {
		g.TurnStartTime = time.Now().UTC()
	}
	if loserID, reason, over := g.position.Result(); over {
		return true, s.finishGame(ctx, g, loserID, reason)
	}
	return false, s.repo.SaveGame(ctx, g.GameModel)
}

// broadcastState is sendState for all players of the game, and for those who watch it.
func (s *Service) broadcastState(ctx context.Context, gameState *game) {
	for _, id := range gameState.PlayerIDs {
		s.sendState(ctx, id, gameState)
	}
	s.sendToWatchers(ctx, gameState)
}
