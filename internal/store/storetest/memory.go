// Package storetest provides an in-memory repository for tests that must run without PostgreSQL.
package storetest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/rating"
	"github.com/google/uuid"
)

// Memory behaves like store.Postgres. Games are copied when they are saved and loaded.
type Memory struct {
	mu       sync.Mutex
	users    map[string]*auth.User
	sessions map[string]int64
	games    map[string]*db.GameModel
	lobby    map[string]db.LobbyEntry
	online   map[string]bool
	blocked  map[string]chan struct{}
	queries  chan struct{} // not nil while FilterFinishedGames is blocked
}

// NewMemory returns an empty repository.
func NewMemory() *Memory {
	return &Memory{
		users:    make(map[string]*auth.User),
		sessions: make(map[string]int64),
		games:    make(map[string]*db.GameModel),
		lobby:    make(map[string]db.LobbyEntry),
		online:   make(map[string]bool),
		blocked:  make(map[string]chan struct{}),
	}
}

// AddUser creates a user with session 1 and returns their ID.
func (m *Memory) AddUser(playerRating int) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := uuid.NewString()
	m.users[id] = &auth.User{ID: id, Username: "user_" + id[:8], Rating: playerRating}
	m.sessions[id] = 1
	return id
}

// ReplaceSession acts as a login from another device.
func (m *Memory) ReplaceSession(userID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[userID]++
}

// IsOnline returns the flag set by UpdatePlayerConnected.
func (m *Memory) IsOnline(playerID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.online[playerID]
}

// SetSearchStart changes the time when the player began to search for a game.
func (m *Memory) SetSearchStart(playerID string, start time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.lobby[playerID]
	e.SearchStartedAt = start
	m.lobby[playerID] = e
}

// BlockSaves makes saving the game wait until release is called.
func (m *Memory) BlockSaves(gameID string) (release func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch := make(chan struct{})
	m.blocked[gameID] = ch
	return sync.OnceFunc(func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.blocked, gameID)
		close(ch)
	})
}

// BlockFinishedQuery makes FilterFinishedGames wait until release is called.
func (m *Memory) BlockFinishedQuery() (release func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch := make(chan struct{})
	m.queries = ch
	return sync.OnceFunc(func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.queries = nil
		close(ch)
	})
}

func wait(ctx context.Context, ch <-chan struct{}) error {
	if ch == nil {
		return ctx.Err()
	}
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func clone(g *db.GameModel) *db.GameModel {
	c := *g
	c.Deck = slices.Clone(g.Deck)
	c.PendingAttacks = slices.Clone(g.PendingAttacks)
	c.DiscardedCards = slices.Clone(g.DiscardedCards)
	c.TableCards = maps.Clone(g.TableCards)
	c.Players = make([]*db.PlayerModel, len(g.Players))
	for i, p := range g.Players {
		player := *p
		player.Hand = slices.Clone(p.Hand)
		c.Players[i] = &player
	}
	return &c
}

// LoadGame implements play.GameRepository.
func (m *Memory) LoadGame(ctx context.Context, gameID string) (*db.GameModel, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.games[gameID]
	if g == nil {
		return nil, fmt.Errorf("game %s not found", gameID)
	}
	g = clone(g)
	for _, p := range g.Players {
		p.Connected = m.online[p.ID]
	}
	return g, nil
}

// CreateGame implements lobby.LobbyRepository.
func (m *Memory) CreateGame(_ context.Context, game *db.GameModel) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.games[game.ID] != nil {
		return fmt.Errorf("game %s already exists", game.ID)
	}
	for _, p := range game.Players {
		if _, known := m.online[p.ID]; !known {
			m.online[p.ID] = p.Connected
		}
	}
	m.games[game.ID] = clone(game)
	return nil
}

// SaveGame implements play.GameRepository.
func (m *Memory) SaveGame(ctx context.Context, game *db.GameModel) error {
	return m.save(ctx, game, func() {})
}

// FinishGame implements play.GameRepository.
func (m *Memory) FinishGame(ctx context.Context, game *db.GameModel, loserID string) error {
	return m.save(ctx, game, func() {
		if loserID == "" || len(game.Players) != 2 {
			return
		}
		winner, loser := m.users[game.Players[0].ID], m.users[game.Players[1].ID]
		if winner.ID == loserID {
			winner, loser = loser, winner
		}
		dw, dl := rating.DeltasAfterMatch(winner.Rating, loser.Rating, winner.Wins+winner.Losses, loser.Wins+loser.Losses)
		winner.Wins++
		loser.Losses++
		winner.Rating = max(rating.Floor, winner.Rating+dw)
		loser.Rating = max(rating.Floor, loser.Rating+dl)
	})
}

func (m *Memory) save(ctx context.Context, game *db.GameModel, extra func()) error {
	m.mu.Lock()
	blocked := m.blocked[game.ID]
	m.mu.Unlock()
	if err := wait(ctx, blocked); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if old := m.games[game.ID]; old == nil || old.Finished {
		return fmt.Errorf("save game: %w", db.ErrGameFinished)
	}
	m.games[game.ID] = clone(game)
	extra()
	return nil
}

// GetActiveGameForPlayer implements play.GameRepository and lobby.LobbyRepository.
func (m *Memory) GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, g := range m.games {
		if !g.Finished && slices.ContainsFunc(g.Players, func(p *db.PlayerModel) bool { return p.ID == playerID }) {
			return id, nil
		}
	}
	return "", nil
}

// GetExpiredGames implements play.GameRepository.
func (m *Memory) GetExpiredGames(_ context.Context, startedBefore time.Time) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []string
	for id, g := range m.games {
		if !g.Finished && !g.TurnStartTime.IsZero() && !g.TurnStartTime.After(startedBefore) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// FilterFinishedGames implements play.GameRepository.
func (m *Memory) FilterFinishedGames(ctx context.Context, gameIDs []string) ([]string, error) {
	m.mu.Lock()
	blocked := m.queries
	m.mu.Unlock()
	if err := wait(ctx, blocked); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var finished []string
	for _, id := range gameIDs {
		if g := m.games[id]; g != nil && g.Finished {
			finished = append(finished, id)
		}
	}
	return finished, nil
}

// LobbyUpsert implements lobby.LobbyRepository.
func (m *Memory) LobbyUpsert(_ context.Context, playerID string, ready bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user := m.users[playerID]
	if user == nil {
		return errors.New("user does not exist")
	}
	e, exists := m.lobby[playerID]
	if !exists || ready && !e.Ready {
		e.SearchStartedAt = time.Now()
	}
	e.PlayerID, e.Ready, e.Rating = playerID, ready, user.Rating
	m.lobby[playerID] = e
	return nil
}

// LobbyList implements lobby.LobbyRepository.
func (m *Memory) LobbyList(context.Context) ([]db.LobbyEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Collect(maps.Values(m.lobby)), nil
}

// LobbyRemove implements lobby.LobbyRepository.
func (m *Memory) LobbyRemove(_ context.Context, playerID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.lobby, playerID)
	return nil
}

// UpdatePlayerConnected implements lobby.LobbyRepository.
func (m *Memory) UpdatePlayerConnected(_ context.Context, playerID string, connected bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.online[playerID] = connected
	return nil
}

// User implements ws.Accounts.
func (m *Memory) User(_ context.Context, userID string) (*auth.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user := m.users[userID]
	if user == nil {
		return nil, errors.New("user not found")
	}
	c := *user
	return &c, nil
}

// UserOfPlayer implements lobby.Users.
func (m *Memory) UserOfPlayer(ctx context.Context, playerID string) (*auth.User, error) {
	return m.User(ctx, playerID)
}

// Username implements play.Players.
func (m *Memory) Username(ctx context.Context, playerID string) string {
	user, err := m.User(ctx, playerID)
	if err != nil {
		return playerID
	}
	return user.Username
}

// ValidateAccessSession implements ws.Accounts.
func (m *Memory) ValidateAccessSession(_ context.Context, userID string, sessionID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if current, ok := m.sessions[userID]; !ok || current != sessionID {
		return errors.New("access token session mismatch")
	}
	return nil
}
