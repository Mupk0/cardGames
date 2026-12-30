package lobby

import (
	"context"
	"hash/fnv"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/tasks"
	"github.com/Mupk0/cardGames/internal/util"
)

// LobbyRepository stores the players who wait for a game, and creates games for them.
type LobbyRepository interface {
	// LobbyUpsert adds a player or changes their status. The kind is the game that a ready player looks for, "" for
	// the others. The search time starts when ready becomes true or the kind of a ready player changes.
	LobbyUpsert(ctx context.Context, playerID string, ready bool, kind string) error
	LobbyList(ctx context.Context) ([]db.LobbyEntry, error)
	LobbyRemove(ctx context.Context, playerID string) error
	// GetActiveGameForPlayer returns "" if the player has no unfinished game.
	GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error)
	// ListInvites returns the invites that can still be used.
	ListInvites(ctx context.Context) ([]db.Invite, error)
	// SaveInvite adds an invite, instead of an older one of the host, or changes its guest.
	SaveInvite(ctx context.Context, in db.Invite) error
	DeleteInvite(ctx context.Context, code string) error
	// LastGame returns an empty value if the player has finished no game since the given time.
	LastGame(ctx context.Context, playerID string, since time.Time) (db.LastGame, error)
	// CreateGame saves a new game.
	CreateGame(ctx context.Context, game *db.GameModel) error
}

// Connections delivers messages to players. Messages to players who are not connected are dropped.
type Connections interface {
	SendError(ctx context.Context, playerID string, err error)
	Send(ctx context.Context, playerID string, msg any)
	IsConnected(playerID string) bool
	// Count returns how many players are connected, whether in the lobby or in a game.
	Count() int
}

// Games notifies players about the games started for them.
type Games interface {
	AnnounceNewGame(ctx context.Context, gameID string)
}

// Config lists what a Service needs.
type Config struct {
	Repo        LobbyRepository
	Engines     games.Engines
	Connections Connections
	Games       Games
	Tasks       *tasks.Group
	// BotOfferDelay is how long a player searches before a game with the bot is offered. 0 = never
	BotOfferDelay time.Duration
}

// Service manages waiting players and starts games for them.
type Service struct {
	repo    LobbyRepository
	engines games.Engines
	conns   Connections
	games   Games
	tasks   *tasks.Group

	// presence keeps the lobby in step with the connections, see setWaiting. A player has one of the locks, by the id.
	// Nothing else is locked under it.
	presence [64]sync.Mutex

	startGameMutex sync.Mutex // prevents concurrent game starts
	matchmakerOnce sync.Once

	botOfferDelay time.Duration
	// botOffers holds the start of the search in which a player has been offered the bot. Guarded by startGameMutex.
	botOffers map[string]time.Time

	invitesMutex sync.Mutex   // guards invites and rematches; locked before startGameMutex
	invites      []*db.Invite // the same as in the repository
	// closedInvites were closed by their hosts and cannot be accepted. A host who invites again gets the same
	// link until it expires. They are not stored: after a restart the link is a new one.
	closedInvites []*db.Invite
	rematches     []*rematch
	rematchOffers *util.RateLimiter // how many each player has made after each game

	updateScheduled atomic.Bool // a lobby_update is going to be sent
	updateMutex     sync.Mutex  // keeps the updates in order: older numbers must not arrive last
	// shown is what the players in the lobby have been told. Guarded by updateMutex.
	shown map[string]message.LobbyUpdate
}

// New creates a service. The periodic matchmaking is started separately.
func New(cfg Config) *Service {
	return &Service{
		repo: cfg.Repo, engines: cfg.Engines, conns: cfg.Connections, games: cfg.Games, tasks: cfg.Tasks,
		botOfferDelay: cfg.BotOfferDelay, botOffers: make(map[string]time.Time),
		rematchOffers: util.NewRateLimiter(maxRematchOffers, rematchTime),
	}
}

// lockPresence returns the function that unlocks it.
func (s *Service) lockPresence(playerID string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(playerID))
	mu := &s.presence[h.Sum32()%uint32(len(s.presence))]
	mu.Lock()
	return mu.Unlock
}

// setWaiting puts a player into the lobby or changes their status there, unless they have disconnected meanwhile:
// nobody would remove them again, and others would be matched with a player who is not there.
func (s *Service) setWaiting(ctx context.Context, playerID string, ready bool, kind string) error {
	defer s.lockPresence(playerID)()
	if !s.conns.IsConnected(playerID) {
		return nil
	}
	return s.repo.LobbyUpsert(ctx, playerID, ready, kind)
}

// Join adds a connected player to the lobby. Players join not ready.
func (s *Service) Join(ctx context.Context, playerID string) {
	if err := s.setWaiting(ctx, playerID, false, ""); err != nil {
		util.LogErrorContext(ctx, "Error upserting player to lobby", err, "player_id", playerID)
	} else {
		util.LogInfoContext(ctx, "Player joined lobby", "player_id", playerID)
	}
	s.forgetShown(playerID) // the connection is new
	s.scheduleUpdate()
	s.DeclineRematch(ctx, playerID) // offered on another connection
	s.resumeInvite(ctx, playerID)
	s.startMatchesSoon()
}

// PlayerOnline tells the lobby about a connected player who goes straight to their game.
func (s *Service) PlayerOnline() { s.scheduleUpdate() }

// SetReady processes a player's ready status update: true starts the search for an opponent in a game of this
// kind ("" is Durak), which replaces an invite or a rematch.
func (s *Service) SetReady(ctx context.Context, playerID string, ready bool, kind string) {
	kind, err := s.engines.Known(kind)
	if err != nil {
		s.conns.SendError(ctx, playerID, err)
		return
	}
	if !ready {
		kind = ""
	}
	if ready {
		s.CancelInvite(ctx, playerID)
		s.DeclineRematch(ctx, playerID)
		if err := s.checkNoActiveGame(ctx, playerID); err != nil {
			s.conns.SendError(ctx, playerID, err)
			return
		}
	}
	if err := s.setWaiting(ctx, playerID, ready, kind); err != nil {
		util.LogErrorContext(ctx, "Error updating lobby status", err, "player_id", playerID, "ready", ready)
		if ready {
			s.conns.SendError(ctx, playerID, apperr.New(apperr.SearchFailed, "Could not start the search; try again"))
		} else {
			s.conns.SendError(ctx, playerID, apperr.New(apperr.ServerError, "Could not stop the search; try again"))
		}
		return
	}
	s.forgetShown(playerID) // the client expects a reply
	s.scheduleUpdate()
	// Try to start game if enough players are ready
	s.startMatchesSoon()
}

func (s *Service) checkNoActiveGame(ctx context.Context, playerID string) error {
	activeID, err := s.repo.GetActiveGameForPlayer(ctx, playerID)
	if err != nil {
		util.LogErrorContext(ctx, "Error checking for an active game", err, "player_id", playerID)
		return apperr.New(apperr.SearchFailed, "Could not verify game state; try again")
	}
	if activeID != "" {
		return apperr.New(apperr.AlreadyInGame, "You already have an active game. Finish it or rejoin before searching for a new match.")
	}
	return nil
}

// Leave removes a player who has left the lobby on their own, with their invite and rematch.
func (s *Service) Leave(ctx context.Context, playerID string) {
	s.CancelInvite(ctx, playerID)
	s.DeclineRematch(ctx, playerID)
	if err := s.repo.LobbyRemove(ctx, playerID); err != nil {
		util.LogErrorContext(ctx, "Error removing player from lobby", err, "player_id", playerID)
	} else {
		util.LogInfoContext(ctx, "Player left lobby", "player_id", playerID)
	}
	s.scheduleUpdate()
}

// Drop removes a player whose connection is lost, so that they are not matched while disconnected.
// Their invite stays: they may come back. If they already have, nothing changes.
func (s *Service) Drop(ctx context.Context, playerID string) {
	s.DeclineRematch(ctx, playerID)
	defer s.lockPresence(playerID)()
	if s.conns.IsConnected(playerID) {
		return
	}
	if err := s.repo.LobbyRemove(ctx, playerID); err != nil {
		util.LogErrorContext(ctx, "Error removing player from lobby on disconnect", err, "player_id", playerID)
		return
	}
	util.LogInfoContext(ctx, "Player removed from lobby immediately on disconnect", "player_id", playerID)
	s.scheduleUpdate()
}

// updateDelay joins changes of the lobby that follow each other into one lobby_update.
const updateDelay = 150 * time.Millisecond

// scheduleUpdate sends the lobby state to the players in the lobby soon. Changes made in the meantime are
// included, so calling it again before that costs nothing.
func (s *Service) scheduleUpdate() {
	if s.updateScheduled.Swap(true) {
		return
	}
	ctx := s.tasks.Context()
	s.tasks.Go(func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(updateDelay):
		}
		// Before reading the list: a change made after that needs another update
		s.updateScheduled.Store(false)
		s.sendUpdate(ctx)
	})
}

// sendUpdate sends the numbers to the players in the lobby, unless they know them already. Players in a game
// are not in the lobby and do not see it.
func (s *Service) sendUpdate(ctx context.Context) {
	s.updateMutex.Lock()
	defer s.updateMutex.Unlock()
	entries, err := s.repo.LobbyList(ctx)
	if err != nil {
		util.LogWarnContext(ctx, "Error loading the lobby for lobby_update", "error", err)
		return
	}
	// Guests and registered players cannot meet, so each see only the searches that matter to them
	online := s.conns.Count()
	forGuests, forPlayers := newLobbyUpdate(entries, online, true), newLobbyUpdate(entries, online, false)
	shown := make(map[string]message.LobbyUpdate, len(entries)) // without those who have left
	for _, e := range entries {
		current := forPlayers
		if e.Guest {
			current = forGuests
		}
		if last, ok := s.shown[e.PlayerID]; !ok || !sameNumbers(last, current) {
			s.conns.Send(ctx, e.PlayerID, current)
		}
		shown[e.PlayerID] = current
	}
	s.shown = shown
}

func newLobbyUpdate(entries []db.LobbyEntry, online int, guests bool) message.LobbyUpdate {
	update := message.LobbyUpdate{Type: message.TypeLobbyUpdate, Online: online, SearchingByKind: make(map[string]int)}
	for _, e := range entries {
		if e.Ready && e.Guest == guests {
			update.SearchingByKind[e.Kind]++
		}
	}
	update.Searching = update.SearchingByKind[games.Durak]
	return update
}

func sameNumbers(a, b message.LobbyUpdate) bool {
	return a.Online == b.Online && maps.Equal(a.SearchingByKind, b.SearchingByKind)
}

// forgetShown makes the next update reach the player even if nothing has changed.
func (s *Service) forgetShown(playerID string) {
	s.updateMutex.Lock()
	defer s.updateMutex.Unlock()
	delete(s.shown, playerID)
}
