package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Mupk0/cardGames/internal/rating"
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

// RatedGames is what can be watched now.
type RatedGames struct {
	Games  []ActiveGame
	ByKind map[string]int // how many there are of every kind, also those that are not in Games; without the kinds that nobody plays
}

// ListRatedGames returns up to perKind unfinished rated games of every kind, those of the strongest players first.
func (d *DB) ListRatedGames(ctx context.Context, perKind int) (RatedGames, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	rows, err := d.conn.QueryContext(ctx, `
		SELECT id, kind, created_at, deck_size, players, of_kind
		FROM (
			SELECT g.id, g.kind, g.created_at, COALESCE(jsonb_array_length(g.position->'deck'), 0) AS deck_size,
				json_agg(json_build_object('username', u.username, 'rating', COALESCE(r.rating, $2)) ORDER BY u.id) AS players,
				sum(COALESCE(r.rating, $2)) AS strength,
				row_number() OVER (PARTITION BY g.kind ORDER BY sum(COALESCE(r.rating, $2)) DESC, g.id) AS place,
				count(*) OVER (PARTITION BY g.kind) AS of_kind
			FROM games g
			INNER JOIN game_players gp ON gp.game_id = g.id
			INNER JOIN users u ON u.id = gp.player_id
			LEFT JOIN ratings r ON r.user_id = u.id AND r.kind = g.kind
			WHERE NOT g.finished AND g.rated
			GROUP BY g.id
		) listed
		WHERE place <= $1
		ORDER BY strength DESC, id`, perKind, rating.DefaultRating)
	if err != nil {
		return RatedGames{}, fmt.Errorf("list rated games: query: %w", err)
	}
	defer rows.Close()

	games := RatedGames{ByKind: make(map[string]int)}
	for rows.Next() {
		var g ActiveGame
		var players []byte
		var ofKind int
		if err := rows.Scan(&g.ID, &g.Kind, &g.StartTime, &g.DeckSize, &players, &ofKind); err != nil {
			return RatedGames{}, fmt.Errorf("list rated games: scan: %w", err)
		}
		if err := json.Unmarshal(players, &g.Players); err != nil {
			return RatedGames{}, fmt.Errorf("list rated games: players: %w", err)
		}
		games.Games = append(games.Games, g)
		games.ByKind[g.Kind] = ofKind
	}
	if err := rows.Err(); err != nil {
		return RatedGames{}, fmt.Errorf("list rated games: rows: %w", err)
	}
	return games, nil
}
