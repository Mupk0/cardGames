//go:build integration

package store

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/google/uuid"
)

// Run with `make test-integration`: needs DATABASE_URL pointing to a migrated database.
func TestGameHistory(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, os.Getenv("DATABASE_URL"), db.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	repo := NewPostgres(database, auth.NewAccounts(database, 0))
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := database.Conn().Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	newUser := func(rating int) (id, name string) {
		id = uuid.NewString()
		name = "it_" + strings.ReplaceAll(id, "-", "")[:16]
		exec(`INSERT INTO users (id, username, password_hash, rating) VALUES ($1, $2, 'x', $3)`, id, name, rating)
		t.Cleanup(func() {
			exec(`DELETE FROM players WHERE id = $1`, id)
			exec(`DELETE FROM users WHERE id = $1`, id)
		})
		return id, name
	}
	me, myName := newUser(1500)
	bob, bobName := newUser(1500)
	newGame := func() *db.GameModel {
		g := &db.GameModel{
			ID: "it-" + uuid.NewString(), Kind: "durak", CurrentPlayerID: me, PlayerIDs: []string{me, bob}, Position: []byte(`{}`),
		}
		if err := repo.CreateGame(ctx, g); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { exec(`DELETE FROM games WHERE id = $1`, g.ID) })
		return g
	}
	finish := func(loser, reason string) string {
		g := newGame()
		g.Finished, g.WinnerID, g.FinishReason = true, loser, reason
		if err := repo.FinishGame(ctx, g, db.GameEvent{Action: "test"}, loser); err != nil {
			t.Fatal(err)
		}
		if loaded, err := repo.LoadGame(ctx, g.ID); err != nil || loaded.FinishReason != reason {
			t.Errorf("loaded reason = %+v, %v", loaded, err)
		}
		return g.ID
	}
	history := func(player, before string, limit int) []db.HistoryEntry {
		t.Helper()
		entries, err := database.GameHistory(ctx, player, before, limit)
		if err != nil {
			t.Fatal(err)
		}
		return entries
	}
	n := func(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }
	check := func(got db.HistoryEntry, want db.HistoryEntry) {
		t.Helper()
		if got.FinishedAt.IsZero() {
			t.Error("no time")
		}
		got.FinishedAt = want.FinishedAt
		if got != want {
			t.Errorf("got  %+v\nwant %+v", got, want)
		}
	}

	friendly := newGame()
	exec(`UPDATE games SET rated = false WHERE id = $1`, friendly.ID)
	friendly, err = repo.LoadGame(ctx, friendly.ID)
	if err != nil || !friendly.Unrated {
		t.Fatalf("game = %+v, %v", friendly, err)
	}
	friendly.Finished, friendly.WinnerID = true, bob
	if err := repo.FinishGame(ctx, friendly, db.GameEvent{Action: "test"}, bob); err != nil {
		t.Fatal(err)
	}
	if user, err := repo.User(ctx, me); err != nil || user.Rating != 1500 || user.Wins != 0 {
		t.Errorf("a game with a friend has changed the statistics: %+v, %v", user, err)
	}
	check(history(me, "", 1)[0], db.HistoryEntry{GameID: friendly.ID, Kind: "durak", LoserID: bob, Opponent: bobName})
	exec(`DELETE FROM games WHERE id = $1`, friendly.ID)

	withBot := &db.GameModel{ID: "it-" + uuid.NewString(), Kind: "durak", CurrentPlayerID: me, PlayerIDs: []string{me, db.BotID}, Position: []byte(`{}`), Unrated: true}
	if err := repo.CreateGame(ctx, withBot); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { exec(`DELETE FROM games WHERE id = $1`, withBot.ID) })
	withBot.Finished, withBot.WinnerID = true, db.BotID
	if err := repo.FinishGame(ctx, withBot, db.GameEvent{Action: "test"}, db.BotID); err != nil {
		t.Fatal(err)
	}
	if user, err := repo.User(ctx, me); err != nil || user.Rating != 1500 || user.Wins != 0 {
		t.Errorf("a game with the bot has changed the statistics: %+v, %v", user, err)
	}
	if entries := history(me, "", 10); len(entries) != 0 {
		t.Errorf("a game with the bot is in the history: %+v", entries)
	}

	won, draw := finish(bob, "give_up"), finish("", "missed_turns")
	newGame() // not finished: not in the history

	mine := history(me, "", 10)
	if len(mine) != 2 {
		t.Fatalf("history = %+v", mine)
	}
	check(mine[0], db.HistoryEntry{GameID: draw, Kind: "durak", FinishReason: "missed_turns", Opponent: bobName, RatingBefore: n(1524), RatingAfter: n(1524)})
	check(mine[1], db.HistoryEntry{GameID: won, Kind: "durak", LoserID: bob, FinishReason: "give_up", Opponent: bobName, RatingBefore: n(1500), RatingAfter: n(1524)})
	check(history(bob, "", 10)[1], db.HistoryEntry{GameID: won, Kind: "durak", LoserID: bob, FinishReason: "give_up", Opponent: myName, RatingBefore: n(1500), RatingAfter: n(1476)})

	if first := history(me, "", 1); len(first) != 1 || first[0].GameID != draw {
		t.Errorf("first page = %+v", first)
	}
	if next := history(me, draw, 10); len(next) != 1 || next[0].GameID != won {
		t.Errorf("second page = %+v", next)
	}
	if rest := history(me, won, 10); len(rest) != 0 {
		t.Errorf("after the last game: %+v", rest)
	}

	// The opponent of a rematch, and what repeated wins bring
	since := time.Now().Add(-time.Minute)
	if last, err := repo.LastGame(ctx, me, since); last != (db.LastGame{OpponentID: bob, Kind: "durak", Rated: true}) || err != nil {
		t.Errorf("last game = %+v, %v", last, err)
	}
	if last, err := repo.LastGame(ctx, me, time.Now().Add(time.Minute)); last != (db.LastGame{}) || err != nil {
		t.Errorf("long ago: %+v, %v", last, err)
	}
	change := func(id string) int64 {
		t.Helper()
		var diff int64
		if err := database.Conn().QueryRow(`SELECT rating_after - rating_before FROM game_players WHERE game_id = $1 AND player_id = $2`, id, me).Scan(&diff); err != nil {
			t.Fatal(err)
		}
		return diff
	}
	// The first win brought 24. Then the ratings are 1524 and 1476: a win is worth 21 before halving
	if got := change(finish(bob, "cards")); got != 10 {
		t.Errorf("the second win changed the rating by %d, want 10", got)
	}
	if got := change(finish(me, "cards")); got != -29 {
		t.Errorf("the first win of the opponent changed the rating by %d, want -29", got)
	}
	exec(`UPDATE games SET finished_at = now() - interval '4 days' WHERE id IN (SELECT game_id FROM game_players WHERE player_id = $1)`, me)
	if got := change(finish(bob, "cards")); got < 20 {
		t.Errorf("a win after four days changed the rating by %d, want a full change", got)
	}
	exec(`DELETE FROM games WHERE id <> $2 AND id IN (SELECT game_id FROM game_players WHERE player_id = $1)`, me, draw)

	// Columns that may be empty, and an opponent that no longer exists
	exec(`UPDATE games SET finish_reason = NULL WHERE id = $1`, draw)
	exec(`UPDATE game_players SET rating_before = NULL, rating_after = NULL WHERE game_id = $1`, draw)
	exec(`DELETE FROM game_players WHERE game_id = $1 AND player_id = $2`, draw, bob)
	check(history(me, "", 1)[0], db.HistoryEntry{GameID: draw, Kind: "durak"})
}
