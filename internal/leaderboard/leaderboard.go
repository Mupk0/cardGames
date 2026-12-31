// Package leaderboard serves the list of the best players.
package leaderboard

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/util"
)

const size = 10

// Repository is implemented by db.DB.
type Repository interface {
	Leaderboard(ctx context.Context, kind, playerID string, limit int) ([]db.Leader, error)
}

// Player is a row of the leaderboard.
type Player struct {
	Place    int    `json:"place" example:"1"`
	Username string `json:"username" example:"player_one"`
	Rating   int    `json:"rating" example:"1524"`
	Wins     int    `json:"wins"`
	Losses   int    `json:"losses"`
	Me       bool   `json:"me,omitempty"` // the player who asks
}

// Table is the leaderboard, the best players first.
type Table struct {
	Players []Player `json:"players"`
}

// Response documents the successful response.
type Response struct {
	Status string `json:"status" example:"ok"`
	Data   Table  `json:"data"`
}

// Handler returns the leaderboard for the player that authenticate finds in the request.
//
//	@Summary		Leaderboard
//	@Description	Returns 10 players with the highest rating in one kind of game who have won or lost it at least once. If the player who asks is ranked lower, their row is added at the end. Requires `Authorization: Bearer <access JWT>`. Rate limit: 60 requests/minute per IP.
//	@Tags			games
//	@Produce		json
//	@Param			Authorization	header		string	true	"Bearer <access JWT>"
//	@Param			kind			query		string	false	"Which game: durak (default), twenty_one, uno or poker"
//	@Success		200				{object}	Response
//	@Failure		400				{object}	apperr.Response
//	@Failure		401				{object}	apperr.Response
//	@Failure		405				{object}	apperr.Response
//	@Failure		429				{object}	apperr.Response
//	@Failure		500				{object}	apperr.Response
//	@Failure		503				{object}	apperr.Response	"The session could not be checked"
//	@Router			/api/leaderboard [get]
func Handler(repo Repository, engines games.Engines, authenticate func(*http.Request) (playerID string, err error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
			return
		}
		playerID, err := authenticate(r)
		if err != nil {
			apperr.WriteAuth(w, err)
			return
		}
		kind, err := engines.Known(r.URL.Query().Get("kind"))
		if err != nil {
			apperr.Write(w, http.StatusBadRequest, err)
			return
		}
		leaders, err := repo.Leaderboard(r.Context(), kind, playerID, size)
		if err != nil {
			util.LogErrorContext(r.Context(), "Error loading the leaderboard", err, "player_id", playerID)
			apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Error loading the leaderboard"))
			return
		}
		table := Table{Players: make([]Player, 0, len(leaders))}
		for _, l := range leaders {
			table.Players = append(table.Players, Player{
				Place: l.Place, Username: l.Username, Rating: l.Rating, Wins: l.Wins, Losses: l.Losses, Me: l.PlayerID == playerID,
			})
		}
		_ = json.NewEncoder(w).Encode(Response{Status: "ok", Data: table})
	}
}
