package play

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/telemetry"
	"github.com/Mupk0/cardsGo/internal/util"
)

// GameState is what is known about a game besides its stored position. The position itself is loaded
// from the repository before every action.
type GameState struct {
	sync.Mutex
	// missedTurns counts consecutive timeouts per player. It is not persisted: after a server restart
	// players get a fresh chance to return.
	missedTurns map[string]int
}

func (gs *GameState) missedTurnCount(playerID string) int {
	gs.Lock()
	defer gs.Unlock()
	return gs.missedTurns[playerID]
}

func (gs *GameState) recordMissedTurn(playerID string) {
	gs.Lock()
	defer gs.Unlock()
	if gs.missedTurns == nil {
		gs.missedTurns = make(map[string]int)
	}
	gs.missedTurns[playerID]++
}

// recordPlayedTurn is called for real moves only. Selecting an attack card without ending the turn
// does not count, otherwise a player could stall the game forever.
func (gs *GameState) recordPlayedTurn(playerID string) {
	gs.Lock()
	defer gs.Unlock()
	delete(gs.missedTurns, playerID)
}

// inMemory returns the in-memory state of an unfinished game, creating it if necessary.
func (s *Service) inMemory(gameID string) *GameState {
	s.states.Lock()
	defer s.states.Unlock()
	gs := s.states.byID[gameID]
	if gs == nil {
		gs = &GameState{}
		s.states.byID[gameID] = gs
	}
	return gs
}

// clearGameState removes the in-memory state of a finished game.
func (s *Service) clearGameState(gameID string) {
	s.states.Lock()
	defer s.states.Unlock()
	s.forgetGame(gameID)
}

// forgetGame must be called with s.states locked.
func (s *Service) forgetGame(gameID string) {
	delete(s.states.byID, gameID)
	maps.DeleteFunc(s.states.gameOf, func(_, id string) bool { return id == gameID })
}

// rulesState returns the position of a stored game. It shares no hands and no table with the model, so
// a rejected move cannot change the model.
func rulesState(gm *db.GameModel) *gameLogic.State {
	st := &gameLogic.State{
		AttackerID: gm.AttackerID, DefenderID: gm.DefenderID, Phase: gm.Phase, Round: gm.CurrentRound,
		TrumpCard: gm.TrumpCard, Deck: gm.Deck, Pending: slices.Clone(gm.PendingAttacks),
		Table: maps.Clone(gm.TableCards), Discarded: gm.DiscardedCards,
		LastAttack: gm.LastDefendAttack, LastDefence: gm.LastDefendCard,
	}
	for _, p := range gm.Players {
		st.Players = append(st.Players, gameLogic.Player{ID: p.ID, Hand: slices.Clone(p.Hand)})
	}
	return st
}

// applyRulesState is the reverse of rulesState.
func applyRulesState(gm *db.GameModel, st *gameLogic.State) {
	gm.AttackerID, gm.DefenderID, gm.CurrentPlayerID = st.AttackerID, st.DefenderID, st.CurrentPlayerID()
	gm.Phase, gm.CurrentRound = st.Phase, st.Round
	gm.Deck, gm.PendingAttacks, gm.TableCards, gm.DiscardedCards = st.Deck, st.Pending, st.Table, st.Discarded
	gm.LastDefendAttack, gm.LastDefendCard = st.LastAttack, st.LastDefence
	for i, p := range st.Players {
		gm.Players[i].Hand = p.Hand
	}
}

// lockPlayerGame finds the player's active game, locks it (see lockGame) and loads it. If there is no
// active game, it returns nil and there is nothing to unlock. The game may have finished while the lock
// was awaited, so check Finished.
func (s *Service) lockPlayerGame(ctx context.Context, playerID string) (gameState *db.GameModel, gameID string, unlock func()) {
	s.states.Lock()
	known := s.states.gameOf[playerID]
	s.states.Unlock()
	if known != "" {
		if gameState, unlock = s.lockAndLoad(ctx, playerID, known); gameState != nil && !gameState.Finished {
			return gameState, known, unlock
		}
	}

	gameID, err := s.ActiveGame(ctx, playerID)
	if err != nil || gameID == "" {
		return gameState, known, unlock // the known game if it has finished
	}
	if gameState != nil {
		unlock()
	}
	gameState, unlock = s.lockAndLoad(ctx, playerID, gameID)
	return gameState, gameID, unlock
}

// lockAndLoad locks and loads a game of the player and remembers it until it is finished. If loading
// fails, it returns nil and the game is not locked.
func (s *Service) lockAndLoad(ctx context.Context, playerID, gameID string) (*db.GameModel, func()) {
	unlock := s.lockGame(gameID)
	loaded := false
	defer func() {
		if !loaded { // also after a panic: the game would stay locked forever
			unlock()
		}
	}()
	gameState, err := s.repo.LoadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading the player's game", err, "player_id", playerID, "game_id", gameID)
		return nil, nil
	}
	loaded = true
	if gameState.Finished {
		s.clearGameState(gameID)
		return gameState, unlock
	}
	s.inMemory(gameID) // lets the periodic cleanup find the game
	s.states.Lock()
	s.states.gameOf[playerID] = gameID
	s.states.Unlock()
	return gameState, unlock
}

// Reasons for the end of a game, sent to clients as finish_reason.
const (
	reasonCards       = "cards"        // somebody ran out of cards
	reasonGiveUp      = "give_up"      // the loser gave up
	reasonMissedTurns = "missed_turns" // the loser, or both players in a draw, missed too many turns in a row
)

// finishGame marks the game as finished and saves it together with player statistics in a single
// transaction, then drops the in-memory state. An empty loserID means a draw: statistics are unchanged.
//
// When several handlers finish the same game at once, only the first one succeeds; the others get
// db.ErrGameFinished and must not broadcast a result.
func (s *Service) finishGame(ctx context.Context, gm *db.GameModel, loserID, reason string) error {
	gm.Finished = true
	gm.FinishReason = reason
	gm.WinnerID = loserID // In Durak, "winner" is actually the loser (durak)
	gm.CurrentPlayerID = ""
	gm.AttackerID = ""
	gm.DefenderID = ""
	gm.Phase = gameLogic.PhaseFinished
	gm.PendingAttacks = nil

	err := s.repo.FinishGame(ctx, gm, loserID)
	if err == nil {
		telemetry.GamesFinished.Inc()
		util.LogInfoContext(ctx, "Game finished", "game_id", gm.ID, "loser_id", loserID, "reason", reason)
		for _, p := range gm.Players {
			if s.onFinished != nil && s.conns.IsConnected(p.ID) {
				s.onFinished(ctx, p.ID)
			}
		}
	}
	if err == nil || errors.Is(err, db.ErrGameFinished) {
		s.clearGameState(gm.ID)
	}
	return err
}
