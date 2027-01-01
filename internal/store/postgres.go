// Package store implements the repositories of the game, the lobby and the WebSocket server with PostgreSQL.
package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Mupk0/cardGames/internal/auth"
	"github.com/Mupk0/cardGames/internal/db"
)

// Postgres stores games, the lobby and accounts in one database.
type Postgres struct {
	db       *db.DB
	accounts *auth.Accounts
}

// NewPostgres combines the parts of the store.
func NewPostgres(database *db.DB, accounts *auth.Accounts) *Postgres {
	return &Postgres{db: database, accounts: accounts}
}

// LoadGame implements play.GameRepository.
func (p *Postgres) LoadGame(ctx context.Context, gameID string) (*db.GameModel, error) {
	return p.db.LoadGame(ctx, gameID)
}

// CreateGame implements lobby.LobbyRepository.
func (p *Postgres) CreateGame(ctx context.Context, game *db.GameModel) error {
	return p.db.CreateGame(ctx, game)
}

// SaveGame implements play.GameRepository.
func (p *Postgres) SaveGame(ctx context.Context, game *db.GameModel, event db.GameEvent) error {
	return p.db.SaveGame(ctx, game, event)
}

// FinishGame implements play.GameRepository: the game and the statistics are written in one transaction.
// An unrated game has no effect on the statistics.
func (p *Postgres) FinishGame(ctx context.Context, game *db.GameModel, event db.GameEvent, loserID string, absent []string) error {
	var userIDs []string
	err := p.db.SaveGameWith(ctx, game, event, func(tx *sql.Tx) error {
		err := db.NoteUnseenResultTx(ctx, tx, game.ID, game.PlayerIDs, absent)
		if err != nil || game.Unrated {
			return err
		}
		userIDs, err = auth.ApplyMatchResultTx(ctx, tx, game.ID, game.Kind, game.PlayerIDs, loserID)
		return err
	})
	if err != nil {
		return err
	}
	for _, id := range userIDs {
		p.accounts.InvalidateUserCache(id)
	}
	return nil
}

// GetActiveGameForPlayer implements play.GameRepository and lobby.LobbyRepository.
func (p *Postgres) GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error) {
	return p.db.GetActiveGameForPlayer(ctx, playerID)
}

// TakeUnseenResult implements play.GameRepository.
func (p *Postgres) TakeUnseenResult(ctx context.Context, playerID string) (string, error) {
	return p.db.TakeUnseenResult(ctx, playerID)
}

// ListTurns implements play.GameRepository.
func (p *Postgres) ListTurns(ctx context.Context, startedBefore time.Time) ([]db.Turn, error) {
	return p.db.ListTurns(ctx, startedBefore)
}

// FilterFinishedGames implements play.GameRepository.
func (p *Postgres) FilterFinishedGames(ctx context.Context, gameIDs []string) ([]string, error) {
	return p.db.FilterFinishedGames(ctx, gameIDs)
}

// ListRatedGames implements play.GameRepository.
func (p *Postgres) ListRatedGames(ctx context.Context, perKind int) (db.RatedGames, error) {
	return p.db.ListRatedGames(ctx, perKind)
}

// LobbyUpsert implements lobby.LobbyRepository.
func (p *Postgres) LobbyUpsert(ctx context.Context, playerID string, ready bool, kind string) error {
	return p.db.LobbyUpsert(ctx, playerID, ready, kind)
}

// LobbyList implements lobby.LobbyRepository.
func (p *Postgres) LobbyList(ctx context.Context) ([]db.LobbyEntry, error) {
	return p.db.LobbyList(ctx)
}

// LobbyRemove implements lobby.LobbyRepository.
func (p *Postgres) LobbyRemove(ctx context.Context, playerID string) error {
	return p.db.LobbyRemove(ctx, playerID)
}

// ListInvites implements lobby.LobbyRepository.
func (p *Postgres) ListInvites(ctx context.Context) ([]db.Invite, error) {
	return p.db.ListInvites(ctx)
}

// LastGame implements lobby.LobbyRepository.
func (p *Postgres) LastGame(ctx context.Context, playerID string, since time.Time) (db.LastGame, error) {
	return p.db.LastGame(ctx, playerID, since)
}

// SaveInvite implements lobby.LobbyRepository.
func (p *Postgres) SaveInvite(ctx context.Context, in db.Invite) error {
	return p.db.SaveInvite(ctx, in)
}

// DeleteInvite implements lobby.LobbyRepository.
func (p *Postgres) DeleteInvite(ctx context.Context, code string) error {
	return p.db.DeleteInvite(ctx, code)
}

func (p *Postgres) userOfPlayer(ctx context.Context, playerID string) (*auth.User, error) {
	userID, err := p.accounts.GetUserIDFromPlayerIDCached(ctx, playerID)
	if err != nil {
		return nil, err
	}
	return p.accounts.GetUserByIDCached(ctx, userID)
}

// Username implements play.Players. If the user is not found, it returns the player ID.
func (p *Postgres) Username(ctx context.Context, playerID string) string {
	user, err := p.userOfPlayer(ctx, playerID)
	if err != nil {
		return playerID
	}
	return user.Username
}

// Rating implements play.Players. If the user is not found or a guest, it returns 0.
func (p *Postgres) Rating(ctx context.Context, playerID, kind string) int {
	user, err := p.userOfPlayer(ctx, playerID)
	if err != nil || user.Guest {
		return 0
	}
	return user.StatsIn(kind).Rating
}

// User implements ws.Accounts.
func (p *Postgres) User(ctx context.Context, userID string) (*auth.User, error) {
	return p.accounts.GetUserByIDCached(ctx, userID)
}

// ValidateAccessSession implements ws.Accounts.
func (p *Postgres) ValidateAccessSession(ctx context.Context, userID string, sessionID int64) error {
	return p.accounts.ValidateAccessSession(ctx, userID, sessionID)
}
