// Package storetest provides an in-memory repository for tests that must run without PostgreSQL.
package storetest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/Mupk0/cardGames/internal/auth"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/rating"
	"github.com/google/uuid"
)

// Memory behaves like store.Postgres. Games are copied when they are saved and loaded.
type Memory struct {
	mu       sync.Mutex
	users    map[string]*auth.User
	sessions map[string]int64
	games    map[string]*db.GameModel
	events   map[string][]Event // by game
	lobby    map[string]db.LobbyEntry
	invites  map[string]db.Invite // by host
	results  []result             // finished games, the latest last
	unseen   map[string]string    // player -> their last game, if it ended without them
	blocked  map[string]chan struct{}
	queries  chan struct{} // not nil while FilterFinishedGames is blocked
}

// Event is a saved event with the position after it, as in the table game_events.
type Event struct {
	db.GameEvent
	Position json.RawMessage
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
		events:   make(map[string][]Event),
		lobby:    make(map[string]db.LobbyEntry),
		invites:  make(map[string]db.Invite),
		unseen:   make(map[string]string),
		blocked:  make(map[string]chan struct{}),
	}
}

// AddUser creates a user with session 1 and this rating in Durak, and returns their ID.
func (m *Memory) AddUser(playerRating int) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := uuid.NewString()
	m.users[id] = &auth.User{ID: id, Username: "user_" + id[:8]}
	m.setStats(id, games.Durak, rating.Stats{Rating: playerRating})
	m.sessions[id] = 1
	return id
}

// AddGuest creates a user who plays without an account, with session 1.
func (m *Memory) AddGuest() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := uuid.NewString()
	m.users[id] = &auth.User{ID: id, Username: fmt.Sprintf("guest-%d", 10_000+len(m.users)), Guest: true}
	m.sessions[id] = 1
	return id
}

// SetRating gives a player a rating in one kind of game.
func (m *Memory) SetRating(userID, kind string, playerRating int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setStats(userID, kind, rating.Stats{Rating: playerRating})
}

// setStats must be called with m.mu locked. The map is replaced: users that were given out share the old one.
func (m *Memory) setStats(userID, kind string, stats rating.Stats) {
	ratings := map[string]rating.Stats{kind: stats}
	for k, old := range m.users[userID].Ratings {
		if k != kind {
			ratings[k] = old
		}
	}
	m.users[userID].Ratings = ratings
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
	c.PlayerIDs, c.Position = slices.Sorted(slices.Values(g.PlayerIDs)), slices.Clone(g.Position)
	return &c
}

// deckSize does the same as the query of db.ListRatedGames.
func deckSize(g *db.GameModel) int {
	var position struct{ Deck []string }
	_ = json.Unmarshal(g.Position, &position)
	return len(position.Deck)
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
	m.addEvent(game, db.GameEvent{Action: db.EventStart})
	return nil
}

// SaveGame implements play.GameRepository.
func (m *Memory) SaveGame(ctx context.Context, game *db.GameModel, event db.GameEvent) error {
	return m.save(ctx, game, event, func() {})
}

// FinishGame implements play.GameRepository.
func (m *Memory) FinishGame(ctx context.Context, game *db.GameModel, event db.GameEvent, loserID string, absent []string) error {
	return m.save(ctx, game, event, func() {
		for _, id := range game.PlayerIDs {
			delete(m.unseen, id)
			if slices.Contains(absent, id) {
				m.unseen[id] = game.ID
			}
		}
		defer func() { m.results = append(m.results, result{clone(game), time.Now()}) }()
		if game.Unrated || loserID == "" || len(game.PlayerIDs) != 2 {
			return
		}
		winner, loser := m.users[game.PlayerIDs[0]], m.users[game.PlayerIDs[1]]
		if winner.ID == loserID {
			winner, loser = loser, winner
		}
		winsBefore := 0
		for _, r := range m.results {
			if !r.game.Unrated && r.game.Kind == game.Kind && r.game.WinnerID == loser.ID && plays(r.game, winner.ID) && time.Since(r.at) < rating.RepeatWindow {
				winsBefore++
			}
		}
		won, lost := winner.StatsIn(game.Kind), loser.StatsIn(game.Kind)
		dw, dl := rating.DeltasAfterMatch(game.Kind, won, lost, winsBefore)
		won.Wins++
		lost.Losses++
		won.Rating = max(rating.Floor, won.Rating+dw)
		lost.Rating = max(rating.Floor, lost.Rating+dl)
		m.setStats(winner.ID, game.Kind, won)
		m.setStats(loser.ID, game.Kind, lost)
	})
}

func (m *Memory) save(ctx context.Context, game *db.GameModel, event db.GameEvent, extra func()) error {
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
	m.addEvent(game, event)
	extra()
	return nil
}

// addEvent must be called with m.mu locked.
func (m *Memory) addEvent(game *db.GameModel, event db.GameEvent) {
	m.events[game.ID] = append(m.events[game.ID], Event{event, slices.Clone(game.Position)})
}

// Events returns what has happened in a game, in order.
func (m *Memory) Events(gameID string) []Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.events[gameID])
}

// GetActiveGameForPlayer implements play.GameRepository and lobby.LobbyRepository.
func (m *Memory) GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, g := range m.games {
		if !g.Finished && slices.Contains(g.PlayerIDs, playerID) {
			return id, nil
		}
	}
	return "", nil
}

// TakeUnseenResult implements play.GameRepository.
func (m *Memory) TakeUnseenResult(_ context.Context, playerID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.unseen[playerID]
	delete(m.unseen, playerID)
	return id, nil
}

// ListTurns implements play.GameRepository.
func (m *Memory) ListTurns(_ context.Context, startedBefore time.Time) ([]db.Turn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var turns []db.Turn
	for id, g := range m.games {
		if !g.Finished && !g.TurnStartTime.IsZero() && !g.TurnStartTime.After(startedBefore) {
			turns = append(turns, db.Turn{GameID: id, Kind: g.Kind, PlayerID: g.CurrentPlayerID, Start: g.TurnStartTime})
		}
	}
	return turns, nil
}

// ListRatedGames implements play.GameRepository.
func (m *Memory) ListRatedGames(_ context.Context, perKind int) (db.RatedGames, error) {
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
		active := db.ActiveGame{ID: id, Kind: g.Kind, StartTime: g.StartTime, DeckSize: deckSize(g)}
		for _, id := range g.PlayerIDs {
			active.Players = append(active.Players, db.ActivePlayer{Username: m.users[id].Username, Rating: m.users[id].StatsIn(g.Kind).Rating})
		}
		games = append(games, active)
	}
	slices.SortFunc(games, func(a, b db.ActiveGame) int { return total(b) - total(a) })
	listed := db.RatedGames{ByKind: make(map[string]int)}
	for _, g := range games {
		listed.ByKind[g.Kind]++
		if listed.ByKind[g.Kind] <= perKind {
			listed.Games = append(listed.Games, g)
		}
	}
	return listed, nil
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
func (m *Memory) LobbyUpsert(_ context.Context, playerID string, ready bool, kind string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user := m.users[playerID]
	if user == nil {
		return errors.New("user does not exist")
	}
	e, exists := m.lobby[playerID]
	if !exists || ready && (!e.Ready || e.Kind != kind) {
		e.SearchStartedAt = time.Now()
	}
	e.PlayerID, e.Ready, e.Kind, e.Rating, e.Guest = playerID, ready, kind, user.StatsIn(kind).Rating, user.Guest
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
	return slices.Contains(g.PlayerIDs, playerID)
}

// LastGame implements lobby.LobbyRepository.
func (m *Memory) LastGame(_ context.Context, playerID string, since time.Time) (db.LastGame, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range slices.Backward(m.results) {
		if !plays(r.game, playerID) || !r.at.After(since) {
			continue
		}
		for _, id := range r.game.PlayerIDs {
			if id != playerID {
				return db.LastGame{GameID: r.game.ID, OpponentID: id, Kind: r.game.Kind, Rated: !r.game.Unrated}, nil
			}
		}
	}
	return db.LastGame{}, nil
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

// Rating implements play.Players. If the user is not found or a guest, it returns 0.
func (m *Memory) Rating(ctx context.Context, playerID, kind string) int {
	user, err := m.User(ctx, playerID)
	if err != nil || user.Guest {
		return 0
	}
	return user.StatsIn(kind).Rating
}

// ValidateAccessSession implements ws.Accounts.
func (m *Memory) ValidateAccessSession(_ context.Context, userID string, sessionID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if current, ok := m.sessions[userID]; !ok || current != sessionID {
		return auth.ErrSessionEnded
	}
	return nil
}
