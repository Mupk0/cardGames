package play

import (
	"context"
	"sync"

	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/util"
)

// GameState is the table of a game kept in memory between actions.
type GameState struct {
	sync.Mutex
	attackCards      map[string]string // attacker card -> defender card (empty if not defended) - committed cards on board
	pendingAttacks   []string          // cards selected by attacker but not yet committed (not on board yet)
	round            int
	lastDefendAttack string // Last attack card that was defended
	lastDefendCard   string // Last card used to defend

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

func findPlayerIndex(gm *db.GameModel, playerID string) int {
	for i, p := range gm.Players {
		if p.ID == playerID {
			return i
		}
	}
	return -1
}

// lockPlayerGame finds the player's active game, locks it (see lockGame) and loads it. If there is no
// active game, it returns nil and there is nothing to unlock.
func (s *Service) lockPlayerGame(ctx context.Context, playerID string) (gameState *db.GameModel, gameID string, unlock func()) {
	gameID, err := s.ActiveGame(ctx, playerID)
	if err != nil || gameID == "" {
		return nil, "", nil
	}

	unlock = s.lockGame(gameID)
	gameState, err = s.repo.LoadGame(ctx, gameID)
	if err != nil {
		unlock()
		util.LogErrorContext(ctx, "Error loading the player's game", err, "player_id", playerID, "game_id", gameID)
		return nil, "", nil
	}

	return gameState, gameID, unlock
}

// persistGame snapshots the in-memory GameState for the given gameID into the
// supplied GameModel and persists it via db.SaveGame. It is the single
// supported way to write a game from any WebSocket handler so that the contract
// "table_cards / pending_attacks / last_defend_* are always up to date in the
// database" cannot be silently broken by forgetting to copy a field.
//
// Callers MUST NOT hold gs.Lock when invoking this function: persistGame locks
// the in-memory state itself to take a consistent snapshot.
//
// If no in-memory state exists (e.g. the handler already cleared it because
// the game finished), the supplied GameModel is saved as-is, which is the
// correct behaviour: the game is over and only the final fields matter.
//
// If saving fails, the in-memory state is dropped: it already contains the rejected change, while the
// next action must start from what is stored in the database.
func (s *Service) persistGame(ctx context.Context, gameID string, gm *db.GameModel) error {
	s.snapshotGameState(gameID, gm)
	if err := s.repo.SaveGame(ctx, gm); err != nil {
		s.clearGameState(gameID)
		return err
	}
	return nil
}

// snapshotGameState copies the in-memory table state, if any, into gm.
func (s *Service) snapshotGameState(gameID string, gm *db.GameModel) {
	s.states.Lock()
	gs := s.states.byID[gameID]
	s.states.Unlock()

	if gs != nil {
		gs.Lock()
		tableCards := make(map[string]string, len(gs.attackCards))
		for k, v := range gs.attackCards {
			tableCards[k] = v
		}
		pending := make([]string, len(gs.pendingAttacks))
		copy(pending, gs.pendingAttacks)
		lastDefendAttack := gs.lastDefendAttack
		lastDefendCard := gs.lastDefendCard
		gs.Unlock()

		gm.TableCards = tableCards
		gm.PendingAttacks = pending
		gm.LastDefendAttack = lastDefendAttack
		gm.LastDefendCard = lastDefendCard
	}
}

// clearGameState clears and removes the in-memory game state for a given game ID.
// This is used when a game finishes or is reset.
func (s *Service) clearGameState(gameID string) {
	s.states.Lock()
	defer s.states.Unlock()
	delete(s.states.byID, gameID)
	util.LogDebug("Cleared game state from memory", "game_id", gameID)
}

// newGameStateFromModel builds a fresh in-memory GameState hydrated from the
// persistent GameModel. This is the only place where the post-restart contract
// of "DB is the source of truth for table_cards / pending_attacks / last_defend_*"
// is materialised, so both reconnect paths share identical semantics.
func newGameStateFromModel(gameModel *db.GameModel) *GameState {
	pendingAttacks := make([]string, len(gameModel.PendingAttacks))
	copy(pendingAttacks, gameModel.PendingAttacks)

	attackCards := make(map[string]string, len(gameModel.TableCards))
	for k, v := range gameModel.TableCards {
		attackCards[k] = v
	}

	return &GameState{
		attackCards:      attackCards,
		pendingAttacks:   pendingAttacks,
		round:            gameModel.CurrentRound,
		lastDefendAttack: gameModel.LastDefendAttack,
		lastDefendCard:   gameModel.LastDefendCard,
	}
}

// ensureGameStateInitialized ensures that a GameState exists in memory for the given gameID.
// If it doesn't exist, it creates one hydrated from the database via newGameStateFromModel.
// If it already exists, in-memory state is authoritative. The caller must hold the game lock.
// Returns the GameState and whether it was newly created.
func (s *Service) ensureGameStateInitialized(gameID string, gameModel *db.GameModel) (*GameState, bool) {
	s.states.Lock()
	defer s.states.Unlock()

	gs, exists := s.states.byID[gameID]
	if !exists {
		gs = newGameStateFromModel(gameModel)
		s.states.byID[gameID] = gs
		return gs, true
	}

	return gs, false
}

// finishGame marks the game as finished and saves it together with player statistics in a single
// transaction, then drops the in-memory state. An empty loserID means a draw: statistics are unchanged.
//
// When several handlers finish the same game at once, only the first one succeeds; the others get
// db.ErrGameFinished and must not broadcast a result.
func (s *Service) finishGame(ctx context.Context, gameID string, gm *db.GameModel, loserID string) error {
	gm.Finished = true
	gm.WinnerID = loserID // In Durak, "winner" is actually the loser (durak)
	gm.CurrentPlayerID = ""
	gm.AttackerID = ""
	gm.DefenderID = ""
	gm.Phase = gameLogic.PhaseFinished
	s.snapshotGameState(gameID, gm)
	gm.PendingAttacks = []string{}

	err := s.repo.FinishGame(ctx, gm, loserID)
	s.clearGameState(gameID) // on failure as well, see persistGame
	return err
}
