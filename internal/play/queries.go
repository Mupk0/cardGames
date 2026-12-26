package play

import (
	"context"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/util"
)

// RequestState processes a request to get the current game state.
// If gameID is provided, it loads that specific game. Otherwise, it finds the player's active game.
func (s *Service) RequestState(ctx context.Context, playerID string, gameID string) {
	if gameID != "" {
		gameState, err := s.repo.LoadGame(ctx, gameID)
		if err != nil {
			s.conns.SendError(ctx, playerID, apperr.New(apperr.GameNotFound, "Game not found"))
			return
		}
		// Check if game is finished - don't allow reconnection to finished games
		if gameState != nil && gameState.Finished {
			s.conns.SendError(ctx, playerID, apperr.New(apperr.GameFinished, "Cannot reconnect to finished game"))
			util.LogWarnContext(ctx, "Player tried to get state for finished game", "player_id", playerID, "game_id", gameID)
			return
		}
		s.SendState(ctx, playerID, gameID)
	}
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

func findPlayerInGame(gm *db.GameModel, playerID string) *db.PlayerModel {
	for _, p := range gm.Players {
		if p.ID == playerID {
			return p
		}
	}
	return nil
}

// SendState loads the game and sends it to a player. The caller must not hold the game lock.
func (s *Service) SendState(ctx context.Context, playerID, gameID string) {
	unlock := s.lockGame(gameID)
	defer unlock()
	gameState, err := s.repo.LoadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading game for broadcast", err, "player_id", playerID, "game_id", gameID)
		return
	}
	s.sendState(ctx, playerID, gameState)
}

// visiblePhase returns the phase as the player may see it. That the defender has nothing to beat with says
// something about their hand, so only they learn it.
func visiblePhase(gameState *db.GameModel, playerID string) gameLogic.GamePhase {
	if gameState.Phase == gameLogic.PhasePickup && playerID != gameState.DefenderID {
		return gameLogic.PhaseDefend
	}
	return gameState.Phase
}

// sendState sends the current game state to a specific player.
// gameState must be exactly what is stored in the database: just loaded, or just saved with
// saveMove or finishGame and not changed since.
//
// The caller must hold the game lock, otherwise an older state may arrive after a newer one.
func (s *Service) sendState(ctx context.Context, playerID string, gameState *db.GameModel) {
	// Check for context cancellation
	select {
	case <-ctx.Done():
		util.LogDebugContext(ctx, "Context cancelled, skipping broadcast", "player_id", playerID, "game_id", gameState.ID)
		return
	default:
	}

	// Get current player's hand
	player := findPlayerInGame(gameState, playerID)
	if player == nil {
		return
	}

	msg := s.stateMessage(ctx, gameState, playerID, player.Hand)
	if !gameState.Finished { // the in-memory state of a finished game is gone
		msg.MissedTurns = s.inMemory(gameState.ID).missedTurnCount(playerID)
	}
	s.conns.Send(ctx, playerID, msg)
}

// stateMessage describes the game as the player may see it; playerID is "" for those who only watch.
func (s *Service) stateMessage(ctx context.Context, gameState *db.GameModel, playerID string, hand []string) *message.GameState {
	tableCards := gameState.TableCards
	if gameState.Finished || tableCards == nil {
		tableCards = map[string]string{}
	}

	// The opponent must not see the selected cards until the attacker ends the turn, only their number.
	pendingAttacks := gameState.PendingAttacks
	if pendingAttacks == nil || playerID != gameState.AttackerID {
		pendingAttacks = []string{}
	}

	// Build players list with usernames and hand sizes (using optimized structure)
	players := make([]message.Player, 0, len(gameState.Players))
	for _, p := range gameState.Players {
		players = append(players, message.Player{
			ID:       p.ID,
			Username: s.players.Username(ctx, p.ID),
			HandSize: len(p.Hand), // Include hand size for displaying face-down cards
		})
	}

	msg := buildGameStateMessage(gameState.ID, hand, gameState, tableCards, pendingAttacks, players)
	msg.Phase = visiblePhase(gameState, playerID).String()
	msg.PendingAttacksCount = len(gameState.PendingAttacks)
	msg.TurnTimeout = int(s.turnTimeout.Seconds())
	msg.MaxMissedTurns = maxMissedTurns
	return msg
}
