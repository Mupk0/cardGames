package db

import (
	"context"
	"database/sql"
	"fmt"
)

// Hot-path SQL (also used if preparation fails in tests — not used; preparation is mandatory at startup).
const (
	sqlLoadGameMeta = `
		SELECT current_round, current_player, attacker_id, defender_id, phase, trump_card, deck, pending_attacks, discarded_cards, table_cards, last_defend_attack, last_defend_card, winner, finished, created_at, turn_start_time
		FROM games WHERE id=$1`
	sqlLoadGamePlayers = `
		SELECT gp.player_id, gp.hand, COALESCE(p.connected, false) as connected
		FROM game_players gp
		LEFT JOIN players p ON gp.player_id = p.id
		WHERE gp.game_id=$1`
	sqlGetActiveGameForPlayer = `
		SELECT gp.game_id
		FROM game_players gp
		INNER JOIN games g ON g.id = gp.game_id AND NOT g.finished
		WHERE gp.player_id = $1
		LIMIT 1`
	sqlGetActiveGames = `SELECT id FROM games WHERE finished = false`
	sqlLobbyList      = `
		SELECT l.player_id, l.ready, l.search_started_at, u.rating
		FROM lobby l
		INNER JOIN users u ON u.id = l.player_id
		ORDER BY l.search_started_at ASC`
	sqlUserExists           = `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`
	sqlGetFinishedGames     = `SELECT id FROM games WHERE finished = true`
	sqlUpdatePlayerConn     = `UPDATE players SET connected = $1, updated_at = now() WHERE id = $2`
	sqlLobbyRemove          = `DELETE FROM lobby WHERE player_id=$1`
	sqlRemovePlayerFromGame = `DELETE FROM game_players WHERE player_id = $1 AND game_id = $2`
	sqlLobbyEnsurePlayer    = `
		INSERT INTO players (id, connected, user_id, updated_at)
		VALUES ($1, true, $2, now())
		ON CONFLICT (id) DO UPDATE SET 
			connected = true, 
			user_id = COALESCE(players.user_id, EXCLUDED.user_id),
			updated_at = now()`
	sqlLobbyUpsertRow = `
		INSERT INTO lobby (player_id, ready, updated_at, search_started_at)
		VALUES ($1, $2, now(), CASE WHEN $2 THEN now() ELSE now() END)
		ON CONFLICT (player_id) DO UPDATE SET
			ready = EXCLUDED.ready,
			updated_at = now(),
			search_started_at = CASE
				WHEN EXCLUDED.ready AND NOT lobby.ready THEN now()
				WHEN EXCLUDED.ready THEN lobby.search_started_at
				ELSE lobby.search_started_at
			END`
)

type preparedStmts struct {
	loadGameMeta           *sql.Stmt
	loadGamePlayers        *sql.Stmt
	getActiveGameForPlayer *sql.Stmt
	getActiveGames         *sql.Stmt
	lobbyList              *sql.Stmt
	userExists             *sql.Stmt
	getFinishedGames       *sql.Stmt
	updatePlayerConn       *sql.Stmt
	lobbyRemove            *sql.Stmt
	removePlayerFromGame   *sql.Stmt
	lobbyEnsurePlayer      *sql.Stmt
	lobbyUpsertRow         *sql.Stmt
}

var pstmts preparedStmts

// PrepareStatements prepares frequently used queries. Call once after InitDB.
func PrepareStatements(ctx context.Context) error {
	if Conn == nil {
		return fmt.Errorf("prepare statements: database not initialized")
	}
	type prep struct {
		dst **sql.Stmt
		sql string
	}
	steps := []prep{
		{&pstmts.loadGameMeta, sqlLoadGameMeta},
		{&pstmts.loadGamePlayers, sqlLoadGamePlayers},
		{&pstmts.getActiveGameForPlayer, sqlGetActiveGameForPlayer},
		{&pstmts.getActiveGames, sqlGetActiveGames},
		{&pstmts.lobbyList, sqlLobbyList},
		{&pstmts.userExists, sqlUserExists},
		{&pstmts.getFinishedGames, sqlGetFinishedGames},
		{&pstmts.updatePlayerConn, sqlUpdatePlayerConn},
		{&pstmts.lobbyRemove, sqlLobbyRemove},
		{&pstmts.removePlayerFromGame, sqlRemovePlayerFromGame},
		{&pstmts.lobbyEnsurePlayer, sqlLobbyEnsurePlayer},
		{&pstmts.lobbyUpsertRow, sqlLobbyUpsertRow},
	}
	for _, s := range steps {
		st, err := Conn.PrepareContext(ctx, s.sql)
		if err != nil {
			closePreparedStatements()
			return fmt.Errorf("prepare statements: %w", err)
		}
		*s.dst = st
	}
	return nil
}

// ClosePreparedStatements closes prepared statements (e.g. on shutdown).
func ClosePreparedStatements() {
	closePreparedStatements()
}

func closePreparedStatements() {
	closeStmt := func(s *sql.Stmt) {
		if s != nil {
			_ = s.Close()
		}
	}
	closeStmt(pstmts.loadGameMeta)
	closeStmt(pstmts.loadGamePlayers)
	closeStmt(pstmts.getActiveGameForPlayer)
	closeStmt(pstmts.getActiveGames)
	closeStmt(pstmts.lobbyList)
	closeStmt(pstmts.userExists)
	closeStmt(pstmts.getFinishedGames)
	closeStmt(pstmts.updatePlayerConn)
	closeStmt(pstmts.lobbyRemove)
	closeStmt(pstmts.removePlayerFromGame)
	closeStmt(pstmts.lobbyEnsurePlayer)
	closeStmt(pstmts.lobbyUpsertRow)
	pstmts = preparedStmts{}
}

// --- Fallback wrappers (use prepared statement when available, else ad-hoc query) ---

func queryRowLoadGameMeta(ctx context.Context, gameID string) *sql.Row {
	if pstmts.loadGameMeta != nil {
		return pstmts.loadGameMeta.QueryRowContext(ctx, gameID)
	}
	return Conn.QueryRowContext(ctx, sqlLoadGameMeta, gameID)
}

func queryLoadGamePlayers(ctx context.Context, gameID string) (*sql.Rows, error) {
	if pstmts.loadGamePlayers != nil {
		return pstmts.loadGamePlayers.QueryContext(ctx, gameID)
	}
	return Conn.QueryContext(ctx, sqlLoadGamePlayers, gameID)
}

func queryGetActiveGameForPlayer(ctx context.Context, playerID string) (*sql.Rows, error) {
	if pstmts.getActiveGameForPlayer != nil {
		return pstmts.getActiveGameForPlayer.QueryContext(ctx, playerID)
	}
	return Conn.QueryContext(ctx, sqlGetActiveGameForPlayer, playerID)
}

func queryGetActiveGames(ctx context.Context) (*sql.Rows, error) {
	if pstmts.getActiveGames != nil {
		return pstmts.getActiveGames.QueryContext(ctx)
	}
	return Conn.QueryContext(ctx, sqlGetActiveGames)
}

func queryLobbyList(ctx context.Context) (*sql.Rows, error) {
	if pstmts.lobbyList != nil {
		return pstmts.lobbyList.QueryContext(ctx)
	}
	return Conn.QueryContext(ctx, sqlLobbyList)
}

func queryRowUserExists(ctx context.Context, playerID string) *sql.Row {
	if pstmts.userExists != nil {
		return pstmts.userExists.QueryRowContext(ctx, playerID)
	}
	return Conn.QueryRowContext(ctx, sqlUserExists, playerID)
}

func queryGetFinishedGames(ctx context.Context) (*sql.Rows, error) {
	if pstmts.getFinishedGames != nil {
		return pstmts.getFinishedGames.QueryContext(ctx)
	}
	return Conn.QueryContext(ctx, sqlGetFinishedGames)
}

func execUpdatePlayerConnected(ctx context.Context, connected bool, playerID string) (sql.Result, error) {
	if pstmts.updatePlayerConn != nil {
		return pstmts.updatePlayerConn.ExecContext(ctx, connected, playerID)
	}
	return Conn.ExecContext(ctx, sqlUpdatePlayerConn, connected, playerID)
}

func execLobbyRemove(ctx context.Context, playerID string) (sql.Result, error) {
	if pstmts.lobbyRemove != nil {
		return pstmts.lobbyRemove.ExecContext(ctx, playerID)
	}
	return Conn.ExecContext(ctx, sqlLobbyRemove, playerID)
}

func execRemovePlayerFromGame(ctx context.Context, playerID, gameID string) (sql.Result, error) {
	if pstmts.removePlayerFromGame != nil {
		return pstmts.removePlayerFromGame.ExecContext(ctx, playerID, gameID)
	}
	return Conn.ExecContext(ctx, sqlRemovePlayerFromGame, playerID, gameID)
}

func execLobbyEnsurePlayer(ctx context.Context, playerID string) (sql.Result, error) {
	if pstmts.lobbyEnsurePlayer != nil {
		return pstmts.lobbyEnsurePlayer.ExecContext(ctx, playerID, playerID)
	}
	return Conn.ExecContext(ctx, sqlLobbyEnsurePlayer, playerID, playerID)
}

func execLobbyUpsertRow(ctx context.Context, playerID string, ready bool) (sql.Result, error) {
	if pstmts.lobbyUpsertRow != nil {
		return pstmts.lobbyUpsertRow.ExecContext(ctx, playerID, ready)
	}
	return Conn.ExecContext(ctx, sqlLobbyUpsertRow, playerID, ready)
}
