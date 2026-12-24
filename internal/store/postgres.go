// Package store implements the repositories of the game, the lobby and the WebSocket server with PostgreSQL.
package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/db"
)

// Postgres uses the connection opened with db.InitDB.
type Postgres struct{}

// LoadGame implements play.GameRepository.
func (Postgres) LoadGame(ctx context.Context, gameID string) (*db.GameModel, error) {
	return db.LoadGame(ctx, gameID)
}

// SaveGame implements play.GameRepository and lobby.LobbyRepository.
func (Postgres) SaveGame(ctx context.Context, game *db.GameModel) error {
	return db.SaveGame(ctx, game)
}

// FinishGame implements play.GameRepository: the game and the statistics are written in one transaction.
func (Postgres) FinishGame(ctx context.Context, game *db.GameModel, loserID string) error {
	if loserID == "" {
		return db.SaveGame(ctx, game)
	}
	var userIDs []string
	err := db.SaveGameWith(ctx, game, func(tx *sql.Tx) error {
		playerIDs := make([]string, 0, len(game.Players))
		for _, p := range game.Players {
			playerIDs = append(playerIDs, p.ID)
		}
		var err error
		userIDs, err = auth.ApplyMatchResultTx(ctx, tx, playerIDs, loserID)
		return err
	})
	if err != nil {
		return err
	}
	for _, id := range userIDs {
		auth.InvalidateUserCache(id)
	}
	return nil
}

// GetActiveGameForPlayer implements play.GameRepository and lobby.LobbyRepository.
func (Postgres) GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error) {
	return db.GetActiveGameForPlayer(ctx, playerID)
}

// GetExpiredGames implements play.GameRepository.
func (Postgres) GetExpiredGames(ctx context.Context, startedBefore time.Time) ([]string, error) {
	return db.GetExpiredGames(ctx, startedBefore)
}

// FilterFinishedGames implements play.GameRepository.
func (Postgres) FilterFinishedGames(ctx context.Context, gameIDs []string) ([]string, error) {
	return db.FilterFinishedGames(ctx, gameIDs)
}

// LobbyUpsert implements lobby.LobbyRepository.
func (Postgres) LobbyUpsert(ctx context.Context, playerID string, ready bool) error {
	return db.LobbyUpsert(ctx, playerID, ready)
}

// LobbyList implements lobby.LobbyRepository.
func (Postgres) LobbyList(ctx context.Context) ([]db.LobbyEntry, error) {
	return db.LobbyList(ctx)
}

// LobbyRemove implements lobby.LobbyRepository.
func (Postgres) LobbyRemove(ctx context.Context, playerID string) error {
	return db.LobbyRemove(ctx, playerID)
}

// UpdatePlayerConnected implements lobby.LobbyRepository.
func (Postgres) UpdatePlayerConnected(ctx context.Context, playerID string, connected bool) error {
	return db.UpdatePlayerConnected(ctx, playerID, connected)
}

// UserOfPlayer implements lobby.Users.
func (Postgres) UserOfPlayer(ctx context.Context, playerID string) (*auth.User, error) {
	userID, err := auth.GetUserIDFromPlayerIDCached(ctx, db.GetConn(), playerID)
	if err != nil {
		return nil, err
	}
	return auth.GetUserByIDCached(ctx, db.GetConn(), userID)
}

// Username implements play.Players. If the user is not found, it returns the player ID.
func (p Postgres) Username(ctx context.Context, playerID string) string {
	user, err := p.UserOfPlayer(ctx, playerID)
	if err != nil {
		return playerID
	}
	return user.Username
}

// User implements ws.Accounts.
func (Postgres) User(ctx context.Context, userID string) (*auth.User, error) {
	return auth.GetUserByIDCached(ctx, db.GetConn(), userID)
}

// ValidateAccessSession implements ws.Accounts.
func (Postgres) ValidateAccessSession(ctx context.Context, userID string, sessionID int64) error {
	return auth.ValidateAccessSession(ctx, db.Conn, userID, sessionID)
}
