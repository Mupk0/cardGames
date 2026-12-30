// Package history serves the list of games that a player has finished.
package history

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/games"
	"github.com/Mupk0/cardsGo/internal/util"
)

const pageSize = 20

// Repository is implemented by db.DB.
type Repository interface {
	GameHistory(ctx context.Context, playerID, kind, before string, limit int) ([]db.HistoryEntry, error)
}

// Game is a finished game from the point of view of the player who asks.
type Game struct {
	GameID       string    `json:"game_id"`
	Kind         string    `json:"kind" example:"durak"`
	FinishedAt   time.Time `json:"finished_at"`
	Outcome      string    `json:"outcome" enums:"won,lost,draw"`
	FinishReason string    `json:"finish_reason,omitempty" enums:"cards,deals,give_up,missed_turns"`
	Opponent     string    `json:"opponent,omitempty"`
	RatingBefore *int64    `json:"rating_before,omitempty"`
	RatingAfter  *int64    `json:"rating_after,omitempty"`
}

// Page is a part of the history, the latest games first.
type Page struct {
	Games   []Game `json:"games"`
	HasMore bool   `json:"has_more"`
}

// Response documents the successful response.
type Response struct {
	Status string `json:"status" example:"ok"`
	Data   Page   `json:"data"`
}

// Handler returns the history of the player that authenticate finds in the request. If it returns
// apperr.AccountRequired, the player is a guest, who has no history.
//
//	@Summary		Finished games
//	@Description	Returns 20 finished games of the player, the latest first. Requires `Authorization: Bearer <access JWT>`. Rate limit: 60 requests/minute per IP.
//	@Tags			games
//	@Produce		json
//	@Param			Authorization	header		string	true	"Bearer <access JWT>"
//	@Param			kind			query		string	false	"Only games of this kind: durak, twenty_one or uno; all games without it"
//	@Param			before			query		string	false	"Return games that ended before this game: game_id of the last one received"
//	@Success		200				{object}	Response
//	@Failure		400				{object}	apperr.Response
//	@Failure		401				{object}	apperr.Response
//	@Failure		403				{object}	apperr.Response	"The player is a guest"
//	@Failure		405				{object}	apperr.Response
//	@Failure		429				{object}	apperr.Response
//	@Failure		500				{object}	apperr.Response
//	@Router			/api/games [get]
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
			if apperr.From(err).Code == apperr.AccountRequired {
				apperr.Write(w, http.StatusForbidden, err)
				return
			}
			apperr.Write(w, http.StatusUnauthorized, apperr.New(apperr.SessionExpired, "Invalid or expired access token"))
			return
		}
		kind := r.URL.Query().Get("kind")
		if kind != "" {
			if _, err := engines.Known(kind); err != nil {
				apperr.Write(w, http.StatusBadRequest, err)
				return
			}
		}
		before := r.URL.Query().Get("before")
		if before != "" && util.ValidateGameID(before) != nil {
			apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "before must be a game id"))
			return
		}

		entries, err := repo.GameHistory(r.Context(), playerID, kind, before, pageSize+1)
		if err != nil {
			util.LogErrorContext(r.Context(), "Error loading game history", err, "player_id", playerID)
			apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Error loading game history"))
			return
		}
		page := Page{Games: []Game{}, HasMore: len(entries) > pageSize}
		for _, e := range entries[:min(len(entries), pageSize)] {
			page.Games = append(page.Games, newGame(e, playerID))
		}
		_ = json.NewEncoder(w).Encode(Response{Status: "ok", Data: page})
	}
}

func newGame(e db.HistoryEntry, playerID string) Game {
	g := Game{GameID: e.GameID, Kind: e.Kind, FinishedAt: e.FinishedAt.UTC(), Outcome: "won", FinishReason: e.FinishReason, Opponent: e.Opponent}
	switch e.LoserID {
	case "":
		g.Outcome = "draw"
	case playerID:
		g.Outcome = "lost"
	}
	if e.RatingBefore.Valid && e.RatingAfter.Valid {
		g.RatingBefore, g.RatingAfter = &e.RatingBefore.Int64, &e.RatingAfter.Int64
	}
	return g
}
