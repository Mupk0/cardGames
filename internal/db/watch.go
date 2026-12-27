package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// ActiveGame is a short description of an unfinished game.
type ActiveGame struct {
	ID        string
	Kind      string
	StartTime time.Time
	DeckSize  int // 0 if the game has no deck
	Players   []ActivePlayer
}

// ActivePlayer is a player of an ActiveGame.
type ActivePlayer struct {
	Username string `json:"username"`
	Rating   int    `json:"rating"`
}

// ListRatedGames returns unfinished rated games, those of the strongest players first.
func (d *DB) ListRatedGames(ctx context.Context, limit int) ([]ActiveGame, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	rows, err := d.conn.QueryContext(ctx, `
		SELECT g.id, g.kind, g.created_at, COALESCE(jsonb_array_length(g.position->'deck'), 0),
			json_agg(json_build_object('username', u.username, 'rating', u.rating) ORDER BY u.id)
		FROM games g
		INNER JOIN game_players gp ON gp.game_id = g.id
		INNER JOIN users u ON u.id = gp.player_id
		WHERE NOT g.finished AND g.rated
		GROUP BY g.id
		ORDER BY sum(u.rating) DESC, g.id
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("list rated games: query: %w", err)
	}
	defer rows.Close()

	var games []ActiveGame
	for rows.Next() {
		var g ActiveGame
		var players []byte
		if err := rows.Scan(&g.ID, &g.Kind, &g.StartTime, &g.DeckSize, &players); err != nil {
			return nil, fmt.Errorf("list rated games: scan: %w", err)
		}
		if err := json.Unmarshal(players, &g.Players); err != nil {
			return nil, fmt.Errorf("list rated games: players: %w", err)
		}
		games = append(games, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list rated games: rows: %w", err)
	}
	return games, nil
}
