package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

// The tests in this file replace the connection, so they need no database.

const (
	uidA = "550e8400-e29b-41d4-a716-446655440000"
	uidB = "6ba7b810-9dad-11d1-80b4-00c04fd430c8"

	reLobby      = `FROM lobby l`
	reUserExists = `SELECT EXISTS`
	reInsPlayers = `INSERT INTO players`
	reInsLobby   = `INSERT INTO lobby`
	reDelLobby   = `DELETE FROM lobby`
	reInsGame    = `INSERT INTO games`
	reUpdGame    = `UPDATE games SET`
	reInsHands   = `INSERT INTO game_players`
	reInsEvent   = `INSERT INTO game_events`
	reLoadGame   = `SELECT kind, position`
)

var (
	errDB = errors.New("database is down")
	done  = sqlmock.NewResult(0, 1)
)

func mockDB(t *testing.T) (*DB, sqlmock.Sqlmock) {
	t.Helper()
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return New(conn, 0), mock
}

func lobbyRows(ids ...string) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"player_id", "ready", "kind", "search_started_at", "rating", "is_guest"})
	for _, id := range ids {
		rows.AddRow(id, true, "durak", time.Now(), 1500, false)
	}
	return rows
}

func checkLobby(t *testing.T, d *DB, want ...string) {
	t.Helper()
	entries, err := d.LobbyList(t.Context())
	if err != nil || len(entries) != len(want) {
		t.Fatalf("lobby = %v, %v, want %v", entries, err, want)
	}
	for i, id := range want {
		if entries[i].PlayerID != id {
			t.Errorf("entry %d = %s, want %s", i, entries[i].PlayerID, id)
		}
	}
}

func TestLobbyListIsReadOnceUntilChanged(t *testing.T) {
	d, mock := mockDB(t)
	mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows(uidA))
	entries, err := d.LobbyList(t.Context())
	if err != nil || len(entries) != 1 {
		t.Fatalf("%v, %v", entries, err)
	}
	for range 2 { // neither the first list nor a cached one is shared with the caller
		entries[0].PlayerID = "changed by the caller"
		checkLobby(t, d, uidA)
		entries, _ = d.LobbyList(t.Context())
	}

	changes := []struct {
		name   string
		expect func()
		change func() error
	}{
		{"upsert", func() {
			mock.ExpectQuery(reUserExists).WithArgs(uidB).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
			mock.ExpectExec(reInsPlayers).WillReturnResult(done)
			mock.ExpectExec(reInsLobby).WithArgs(uidB, true, "durak").WillReturnResult(done)
		}, func() error { return d.LobbyUpsert(t.Context(), uidB, true, "durak") }},
		{"remove", func() {
			mock.ExpectExec(reDelLobby).WithArgs(uidB).WillReturnResult(done)
		}, func() error { return d.LobbyRemove(t.Context(), uidB) }},
		{"clear", func() {
			mock.ExpectExec(reDelLobby).WillReturnResult(done)
		}, func() error { return d.ClearLobby(t.Context()) }},
	}
	for _, c := range changes {
		c.expect()
		if err := c.change(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows(uidA, uidB))
		checkLobby(t, d, uidA, uidB)
		checkLobby(t, d, uidA, uidB) // cached again
	}
}

func TestEmptyLobbyIsCached(t *testing.T) {
	d, mock := mockDB(t)
	mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows())
	checkLobby(t, d)
	checkLobby(t, d)
}

func TestLobbyListErrorsAreNotCached(t *testing.T) {
	d, mock := mockDB(t)
	mock.ExpectQuery(reLobby).WillReturnError(errDB)
	mock.ExpectQuery(reLobby).WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d", "e", "f"}).AddRow(uidA, "not a bool", "durak", time.Now(), 1500, false))
	mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows(uidA, uidB).RowError(1, errDB)) // half of the list
	for range 3 {
		if entries, err := d.LobbyList(t.Context()); err == nil {
			t.Errorf("lobby = %v, want an error", entries)
		}
	}
	mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows(uidA, uidB))
	checkLobby(t, d, uidA, uidB)
}

func TestLobbyUpsertErrors(t *testing.T) {
	exists := func(v bool) *sqlmock.Rows { return sqlmock.NewRows([]string{"exists"}).AddRow(v) }
	for name, expect := range map[string]func(m sqlmock.Sqlmock){
		"check user":   func(m sqlmock.Sqlmock) { m.ExpectQuery(reUserExists).WillReturnError(errDB) },
		"unknown user": func(m sqlmock.Sqlmock) { m.ExpectQuery(reUserExists).WillReturnRows(exists(false)) },
		"player": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(reUserExists).WillReturnRows(exists(true))
			m.ExpectExec(reInsPlayers).WillReturnError(errDB)
		},
		"lobby": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(reUserExists).WillReturnRows(exists(true))
			m.ExpectExec(reInsPlayers).WillReturnResult(done)
			m.ExpectExec(reInsLobby).WillReturnError(errDB)
		},
	} {
		t.Run(name, func(t *testing.T) {
			d, mock := mockDB(t)
			expect(mock)
			if d.LobbyUpsert(t.Context(), uidA, true, "durak") == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestInvalidIDsDoNotReachTheDatabase(t *testing.T) {
	d, _ := mockDB(t) // any query fails the test
	ctx := t.Context()
	_, loadErr := d.LoadGame(ctx, "bad id")
	_, activeErr := d.GetActiveGameForPlayer(ctx, "bad")
	for name, err := range map[string]error{
		"load": loadErr, "active": activeErr,
		"upsert": d.LobbyUpsert(ctx, "bad", true, "durak"),
		"remove": d.LobbyRemove(ctx, "bad"),
		"save":   d.SaveGame(ctx, &GameModel{ID: "bad id"}, testEvent),
	} {
		if err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if ids, err := d.FilterFinishedGames(ctx, nil); ids != nil || err != nil {
		t.Errorf("no games: %v, %v", ids, err)
	}
}

var testEvent = GameEvent{Action: "test"}

func testGame() *GameModel {
	return &GameModel{ID: "game-1", Kind: "durak", PlayerIDs: []string{uidA, uidB}, Position: []byte(`{"round":1}`), CurrentPlayerID: uidA}
}

func TestIncompleteGameIsNotSaved(t *testing.T) {
	d, _ := mockDB(t) // any query fails the test
	for name, change := range map[string]func(*GameModel){
		"id":             func(g *GameModel) { g.ID = "bad id" },
		"player":         func(g *GameModel) { g.PlayerIDs[1] = "bad" },
		"current player": func(g *GameModel) { g.CurrentPlayerID = "bad" },
		"loser":          func(g *GameModel) { g.WinnerID = "bad" },
		"kind":           func(g *GameModel) { g.Kind = "" },
		"position":       func(g *GameModel) { g.Position = nil },
	} {
		g := testGame()
		change(g)
		if d.SaveGame(t.Context(), g, testEvent) == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if d.SaveGame(t.Context(), testGame(), GameEvent{}) == nil {
		t.Error("no action: want an error")
	}
}

func TestSaveGameRollsBackOnError(t *testing.T) {
	t.Run("update", func(t *testing.T) {
		d, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(reUpdGame).WillReturnError(errDB)
		mock.ExpectRollback()
		if err := d.SaveGame(t.Context(), testGame(), testEvent); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("begin", func(t *testing.T) {
		d, mock := mockDB(t)
		mock.ExpectBegin().WillReturnError(errDB)
		if err := d.SaveGame(t.Context(), testGame(), testEvent); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("already finished", func(t *testing.T) {
		d, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(reUpdGame).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectRollback()
		if err := d.SaveGame(t.Context(), testGame(), testEvent); !errors.Is(err, ErrGameFinished) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("event", func(t *testing.T) {
		d, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(reUpdGame).WillReturnResult(done)
		mock.ExpectExec(reInsEvent).WillReturnError(errDB)
		mock.ExpectRollback()
		if err := d.SaveGame(t.Context(), testGame(), testEvent); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("extra step", func(t *testing.T) {
		d, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(reUpdGame).WillReturnResult(done)
		mock.ExpectExec(reInsEvent).WillReturnResult(done)
		mock.ExpectRollback()
		if err := d.SaveGameWith(t.Context(), testGame(), testEvent, func(*sql.Tx) error { return errDB }); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("commit", func(t *testing.T) {
		d, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(reUpdGame).WillReturnResult(done)
		mock.ExpectExec(reInsEvent).WillReturnResult(done)
		mock.ExpectCommit().WillReturnError(errDB)
		if err := d.SaveGame(t.Context(), testGame(), testEvent); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
	})
}

// gameRow returns a stored game; columns can be replaced by name.
func gameRow(change map[string]any) *sqlmock.Rows {
	columns := []string{"kind", "position", "current", "winner", "finished", "reason", "created", "turn", "rated", "players"}
	values := map[string]any{
		"kind": "durak", "position": []byte(`{"round":1}`), "current": uidA, "winner": "", "finished": false, "reason": "",
		"created": time.Now(), "turn": time.Now(), "rated": true, "players": "{" + uidA + "," + uidB + "}",
	}
	row := make([]driver.Value, len(columns))
	for i, c := range columns {
		row[i] = values[c]
		if v, ok := change[c]; ok {
			row[i] = v
		}
	}
	return sqlmock.NewRows(columns).AddRow(row...)
}

func TestLoadFinishedGame(t *testing.T) {
	d, mock := mockDB(t)
	mock.ExpectQuery(reLoadGame).WillReturnRows(gameRow(map[string]any{"turn": nil, "finished": true}))
	g, err := d.LoadGame(t.Context(), "game-1")
	if err != nil {
		t.Fatal(err)
	}
	if g.Kind != "durak" || len(g.Position) == 0 || g.StartTime.IsZero() || !g.TurnStartTime.IsZero() || !slices.Equal(g.PlayerIDs, []string{uidA, uidB}) {
		t.Errorf("game = %+v", g)
	}
}

func TestLoadGameErrors(t *testing.T) {
	for name, change := range map[string]map[string]any{
		"players": {"players": "broken"}, "player": {"players": "{bad}"}, "current player": {"current": "bad"},
	} {
		t.Run(name, func(t *testing.T) {
			d, mock := mockDB(t)
			mock.ExpectQuery(reLoadGame).WillReturnRows(gameRow(change))
			if g, err := d.LoadGame(t.Context(), "game-1"); err == nil {
				t.Errorf("game = %+v, want an error", g)
			}
		})
	}
	t.Run("not found", func(t *testing.T) {
		d, mock := mockDB(t)
		mock.ExpectQuery(reLoadGame).WillReturnError(sql.ErrNoRows)
		if _, err := d.LoadGame(t.Context(), "game-1"); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("error = %v", err)
		}
	})
}

func TestGameLookupErrors(t *testing.T) {
	ctx := t.Context()
	lookups := map[string]func(*DB) error{
		`SELECT gp.game_id`:      func(d *DB) error { _, err := d.GetActiveGameForPlayer(ctx, uidA); return err },
		`turn_start_time <=`:     func(d *DB) error { _, err := d.ListTurns(ctx, time.Now()); return err },
		`WHERE finished AND id`:  func(d *DB) error { _, err := d.FilterFinishedGames(ctx, []string{"g"}); return err },
		`AND g.rated`:            func(d *DB) error { _, err := d.ListRatedGames(ctx, 5); return err },
		`turn_start_time <= \$1`: func(d *DB) error { _, err := d.CountOverdueGames(ctx, time.Now()); return err },
		`SELECT count`:           func(d *DB) error { _, err := d.CountActiveGames(ctx); return err },
	}
	for query, lookup := range lookups {
		d, mock := mockDB(t)
		mock.ExpectQuery(query).WillReturnError(errDB)
		if err := lookup(d); !errors.Is(err, errDB) {
			t.Errorf("%s: error = %v", query, err)
		}
	}
	d, mock := mockDB(t)
	mock.ExpectQuery(`FROM game_players gp`).WillReturnError(errDB)
	mock.ExpectQuery(`FROM game_players gp`).WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d", "e", "f", "g", "h"}).
		AddRow("g1", "durak", time.Now(), "", "", "", nil, nil).AddRow("g2", "durak", time.Now(), "", "", "", nil, nil).RowError(1, errDB))
	for range 2 {
		if entries, err := d.GameHistory(ctx, uidA, "", "", 10); !errors.Is(err, errDB) || entries != nil {
			t.Errorf("history = %v, %v", entries, err)
		}
	}
	d, mock = mockDB(t)
	mock.ExpectQuery(`FROM ratings`).WillReturnError(errDB)
	mock.ExpectQuery(`FROM ratings`).WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d", "e", "f"}).
		AddRow(uidA, 1, "a", 1500, 1, 0).AddRow(uidB, 1, "b", 1500, 1, 0).RowError(1, errDB))
	for range 2 {
		if leaders, err := d.Leaderboard(ctx, "durak", uidA, 10); !errors.Is(err, errDB) || leaders != nil {
			t.Errorf("leaderboard = %v, %v", leaders, err)
		}
	}
	for query, rows := range map[string]*sqlmock.Rows{
		`turn_start_time <=`: sqlmock.NewRows([]string{"id", "kind", "current_player", "turn_start_time"}).
			AddRow("a", "durak", uidA, time.Now()).AddRow("b", "durak", uidA, time.Now()),
		`WHERE finished AND id`: sqlmock.NewRows([]string{"id"}).AddRow("a").AddRow("b"),
	} {
		d, mock := mockDB(t)
		mock.ExpectQuery(query).WillReturnRows(rows.RowError(1, errDB))
		if err := lookups[query](d); !errors.Is(err, errDB) { // an incomplete list must not be used
			t.Errorf("%s: error = %v", query, err)
		}
	}
}

func TestCreateGame(t *testing.T) {
	d, mock := mockDB(t)
	mock.ExpectBegin()
	for _, step := range []string{reInsGame, reInsPlayers, reInsHands, reInsEvent} { // the order of foreign keys
		mock.ExpectExec(step).WillReturnResult(done)
	}
	mock.ExpectCommit()
	if err := d.CreateGame(t.Context(), testGame()); err != nil {
		t.Error(err)
	}
	mock.ExpectBegin()
	mock.ExpectExec(reInsGame).WillReturnResult(done)
	mock.ExpectExec(reInsPlayers).WillReturnError(errDB)
	mock.ExpectRollback()
	if err := d.CreateGame(t.Context(), testGame()); !errors.Is(err, errDB) {
		t.Errorf("error = %v", err)
	}
}

func TestPreparedStatements(t *testing.T) {
	t.Run("are used", func(t *testing.T) {
		d, mock := mockDB(t)
		mock.MatchExpectationsInOrder(false)
		load := mock.ExpectPrepare(reLoadGame).WillBeClosed()
		update, event := mock.ExpectPrepare(reUpdGame).WillBeClosed(), mock.ExpectPrepare(reInsEvent).WillBeClosed()
		for _, query := range []string{`SELECT gp.game_id`, `turn_start_time <=`, reLobby, reUserExists, reDelLobby, reInsPlayers, reInsLobby, `UPDATE game_players SET result_unseen`} {
			mock.ExpectPrepare(query).WillBeClosed()
		}
		if err := d.prepareStatements(t.Context()); err != nil {
			t.Fatal(err)
		}
		load.ExpectQuery().WillReturnRows(gameRow(nil))
		if _, err := d.LoadGame(t.Context(), "game-1"); err != nil {
			t.Error(err)
		}
		mock.ExpectBegin()
		update.ExpectExec().WillReturnResult(done)
		event.ExpectExec().WillReturnResult(done)
		mock.ExpectCommit()
		game := &GameModel{ID: "game-1", Kind: "durak", PlayerIDs: []string{uidA, uidB}, Position: []byte(`{}`)}
		if err := d.SaveGame(t.Context(), game, GameEvent{Action: "end_turn"}); err != nil {
			t.Error(err)
		}
		mock.ExpectClose()
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	t.Run("failure closes the prepared ones", func(t *testing.T) {
		d, mock := mockDB(t)
		mock.ExpectPrepare(reLoadGame).WillBeClosed()
		mock.ExpectPrepare(`SELECT gp.game_id`).WillReturnError(errDB)
		if err := d.prepareStatements(t.Context()); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
		if len(d.stmts) != 0 {
			t.Error("some statements are left")
		}
	})
}

func TestQueryTimeout(t *testing.T) {
	for set, want := range map[time.Duration]time.Duration{0: 10 * time.Second, time.Minute: time.Minute} {
		ctx, cancel := New(nil, set).WithTimeout(context.Background())
		deadline, ok := ctx.Deadline()
		cancel()
		if left := time.Until(deadline); !ok || left > want || left < want-5*time.Second {
			t.Errorf("timeout %v: %v left", set, left)
		}
	}
	d, mock := mockDB(t)
	d.queryTimeout = 50 * time.Millisecond
	mock.ExpectQuery(reLoadGame).WillDelayFor(10 * time.Second).WillReturnRows(gameRow(nil))
	if _, err := d.LoadGame(context.Background(), "game-1"); err == nil {
		t.Error("a slow query was not stopped")
	}
}

func TestRestartTurns(t *testing.T) {
	d, mock := mockDB(t)
	mock.ExpectExec(`UPDATE games SET turn_start_time`).WillReturnResult(sqlmock.NewResult(0, 3))
	if n, err := d.RestartTurns(t.Context()); err != nil || n != 3 {
		t.Errorf("%d, %v", n, err)
	}
	mock.ExpectExec(`UPDATE games SET turn_start_time`).WillReturnError(errors.New("no connection"))
	if _, err := d.RestartTurns(t.Context()); err == nil {
		t.Error("the error is lost")
	}
}
