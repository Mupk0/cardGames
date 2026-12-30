package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Mupk0/cardGames/internal/util"
	"github.com/lib/pq"
)

// A player is told only about their last game, so the results of the older ones do not wait any more.
const (
	sqlNoteUnseenResult = `
		UPDATE game_players SET result_unseen = (game_id = $1)
		WHERE (game_id = $1 AND player_id = ANY($3)) OR (result_unseen AND player_id = ANY($2))`
	sqlTakeUnseenResult = `UPDATE game_players SET result_unseen = false WHERE player_id = $1 AND result_unseen RETURNING game_id`
)

// NoteUnseenResultTx remembers which players of a game that ends in this transaction were absent.
func NoteUnseenResultTx(ctx context.Context, tx *sql.Tx, gameID string, playerIDs, absent []string) error {
	if _, err := tx.ExecContext(ctx, sqlNoteUnseenResult, gameID, pq.Array(playerIDs), pq.Array(absent)); err != nil {
		return fmt.Errorf("note an unseen result (gameID=%s): %w", gameID, err)
	}
	return nil
}

// TakeUnseenResult returns the last game of the player if it ended without them, or "". The next call returns "".
func (d *DB) TakeUnseenResult(ctx context.Context, playerID string) (string, error) {
	if err := util.ValidatePlayerID(playerID); err != nil {
		return "", fmt.Errorf("take an unseen result: %w", err)
	}
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	var gameID string
	err := d.queryRow(ctx, sqlTakeUnseenResult, playerID).Scan(&gameID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("take an unseen result (playerID=%s): %w", playerID, err)
	}
	return gameID, nil
}
