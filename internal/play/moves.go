package play

import (
	"context"
	"errors"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/util"
)

// PlayCard selects a card for the attack, throws it in or beats attackCard with it, see State.PlayCard.
func (s *Service) PlayCard(ctx context.Context, playerID, card, attackCard string) {
	if card == "" {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.InvalidRequest, "Invalid card: card field is required"))
		return
	}
	s.move(ctx, playerID, "play_card", func(st *gameLogic.State) (played bool, err error) {
		// Selecting an attack card is not a played turn, see recordPlayedTurn.
		played = st.Phase != gameLogic.PhaseAttack
		_, err = st.PlayCard(playerID, card, attackCard)
		return played, err
	})
}

// UnselectCard takes a selected card back from the attack. Like selecting, it is not a played turn.
func (s *Service) UnselectCard(ctx context.Context, playerID, card string) {
	s.move(ctx, playerID, "unselect_card", func(st *gameLogic.State) (bool, error) {
		return false, st.UnselectCard(playerID, card)
	})
}

// EndTurn puts the attacker's selected cards on the table, or ends the round after a defence.
func (s *Service) EndTurn(ctx context.Context, playerID string) {
	s.move(ctx, playerID, "end_turn", func(st *gameLogic.State) (bool, error) {
		return true, st.EndTurn(playerID)
	})
}

// Pickup gives the cards on the table to the defender, who cannot or does not want to beat them.
func (s *Service) Pickup(ctx context.Context, playerID string) {
	s.move(ctx, playerID, "pickup", func(st *gameLogic.State) (bool, error) {
		return true, st.Pickup(playerID)
	})
}

// move applies a player's action to their active game. played is false if the action does not count as a
// turn. The rules are in the game package; this function loads and saves the game and sends the result.
func (s *Service) move(ctx context.Context, playerID, action string, apply func(*gameLogic.State) (played bool, err error)) {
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

	st := rulesState(gameState)
	played, err := apply(st)
	if err != nil {
		util.LogDebugContext(ctx, "Move rejected", "player_id", playerID, "game_id", gameID, "action", action, "reason", err.Error())
		s.conns.SendError(ctx, playerID, err)
		return
	}
	finished, err := s.saveMove(ctx, gameState, st)
	if err != nil {
		if !errors.Is(err, db.ErrGameFinished) {
			util.LogErrorContext(ctx, "Error saving move", err, "player_id", playerID, "game_id", gameID, "action", action)
		}
		s.conns.SendError(ctx, playerID, apperr.New(apperr.ServerError, "Error saving game state"))
		return
	}
	util.LogInfoContext(ctx, "Move played", "player_id", playerID, "game_id", gameID, "action", action, "phase", gameState.Phase, "round", gameState.CurrentRound)

	if played && !finished {
		s.inMemory(gameID).recordPlayedTurn(playerID)
	}
	s.broadcastState(ctx, gameState)
}

// saveMove writes the position after a move to the game and stores it. If the move has decided the game,
// the result is saved in the same transaction: a decided game must not stay unfinished.
func (s *Service) saveMove(ctx context.Context, gameState *db.GameModel, st *gameLogic.State) (finished bool, err error) {
	previous, round, attack := gameState.CurrentPlayerID, gameState.CurrentRound, len(gameState.TableCards)
	applyRulesState(gameState, st)
	if gameState.CurrentPlayerID != previous || gameState.CurrentRound != round || len(gameState.TableCards) > attack {
		// The next player gets a full turn, and so does the defender when a card is thrown in
		gameState.TurnStartTime = time.Now().UTC()
	}
	if loserID, over := st.Result(); over {
		return true, s.finishGame(ctx, gameState, loserID, message.FinishReasonCards)
	}
	return false, s.repo.SaveGame(ctx, gameState)
}

// broadcastState is sendState for all players of the game, and for those who watch it.
func (s *Service) broadcastState(ctx context.Context, gameState *db.GameModel) {
	for _, p := range gameState.Players {
		s.sendState(ctx, p.ID, gameState)
	}
	s.sendToWatchers(ctx, gameState)
}
