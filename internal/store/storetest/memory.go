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
	invites  map[string]db.Invite // by host
	results  []result             // finished games, the latest last
	blocked  map[string]chan struct{}
	queries  chan struct{} // not nil while FilterFinishedGames is blocked
}

type result struct {
	game *db.GameModel
	at   time.Time
}

// NewMemory returns an empty repository.
func NewMemory() *Memory {
	return &Memory{
		users:    make(map[string]*auth.User),
		sessions: make(map[string]int64),
		games:    make(map[string]*db.GameModel),
		lobby:    make(map[string]db.LobbyEntry),
		invites:  make(map[string]db.Invite),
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
	return clone(g), nil
}

// CreateGame implements lobby.LobbyRepository.
func (m *Memory) CreateGame(_ context.Context, game *db.GameModel) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.games[game.ID] != nil {
		return fmt.Errorf("game %s already exists", game.ID)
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
		defer func() { m.results = append(m.results, result{clone(game), time.Now()}) }()
		if game.Unrated || loserID == "" || len(game.Players) != 2 {
			return
		}
		winner, loser := m.users[game.Players[0].ID], m.users[game.Players[1].ID]
		if winner.ID == loserID {
			winner, loser = loser, winner
		}
		winsBefore := 0
		for _, r := range m.results {
			if !r.game.Unrated && r.game.WinnerID == loser.ID && plays(r.game, winner.ID) && time.Since(r.at) < rating.RepeatWindow {
				winsBefore++
			}
		}
		dw, dl := rating.DeltasAfterMatch(winner.Rating, loser.Rating, winner.Wins+winner.Losses, loser.Wins+loser.Losses, winsBefore)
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

// ListRatedGames implements play.GameRepository.
func (m *Memory) ListRatedGames(_ context.Context, limit int) ([]db.ActiveGame, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var games []db.ActiveGame
	total := func(g db.ActiveGame) (sum int) {
		for _, p := range g.Players {
			sum += p.Rating
		}
		return sum
	}
	for id, g := range m.games {
		if g.Finished || g.Unrated {
			continue
		}
		active := db.ActiveGame{ID: id, StartTime: g.StartTime, DeckSize: len(g.Deck)}
		for _, p := range g.Players {
			active.Players = append(active.Players, db.ActivePlayer{Username: m.users[p.ID].Username, Rating: m.users[p.ID].Rating})
		}
		games = append(games, active)
	}
	slices.SortFunc(games, func(a, b db.ActiveGame) int { return total(b) - total(a) })
	return games[:min(limit, len(games))], nil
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

// ListInvites implements lobby.LobbyRepository.
func (m *Memory) ListInvites(context.Context) ([]db.Invite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Collect(maps.Values(m.invites)), nil
}

func plays(g *db.GameModel, playerID string) bool {
	return slices.ContainsFunc(g.Players, func(p *db.PlayerModel) bool { return p.ID == playerID })
}

// LastOpponent implements lobby.LobbyRepository.
func (m *Memory) LastOpponent(_ context.Context, playerID string, since time.Time) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range slices.Backward(m.results) {
		if !plays(r.game, playerID) || !r.at.After(since) {
			continue
		}
		for _, p := range r.game.Players {
			if p.ID != playerID {
				return p.ID, !r.game.Unrated, nil
			}
		}
	}
	return "", false, nil
}

// SaveInvite implements lobby.LobbyRepository.
func (m *Memory) SaveInvite(_ context.Context, in db.Invite) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.invites[in.HostID] = in
	return nil
}

// DeleteInvite implements lobby.LobbyRepository.
func (m *Memory) DeleteInvite(_ context.Context, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	maps.DeleteFunc(m.invites, func(_ string, in db.Invite) bool { return in.Code == code })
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
