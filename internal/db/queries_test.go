package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
)

// The tests in this file replace the connection, so they need no database.

const (
	uidA = "550e8400-e29b-41d4-a716-446655440000"
	uidB = "6ba7b810-9dad-11d1-80b4-00c04fd430c8"

	reLobby       = `FROM lobby l`
	reUserExists  = `SELECT EXISTS`
	reInsPlayers  = `INSERT INTO players`
	reInsLobby    = `INSERT INTO lobby`
	reDelLobby    = `DELETE FROM lobby`
	reInsGame     = `INSERT INTO games`
	reInsHands    = `INSERT INTO game_players`
	reLoadGame    = `SELECT current_round`
	reLoadPlayers = `SELECT gp.player_id, gp.hand`
)

var (
	errDB = errors.New("database is down")
	done  = sqlmock.NewResult(0, 1)
)

func mockConn(t *testing.T) sqlmock.Sqlmock {
	t.Helper()
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	oldConn, oldStmts := Conn, pstmts
	Conn, pstmts = conn, preparedStmts{}
	invalidateLobbyListCache()
	t.Cleanup(func() {
		Conn, pstmts = oldConn, oldStmts
		invalidateLobbyListCache()
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return mock
}

func lobbyRows(ids ...string) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"player_id", "ready", "search_started_at", "rating"})
	for _, id := range ids {
		rows.AddRow(id, true, time.Now(), 1500)
	}
	return rows
}

func checkLobby(t *testing.T, want ...string) {
	t.Helper()
	entries, err := LobbyList(t.Context())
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
	mock := mockConn(t)
	mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows(uidA))
	entries, err := LobbyList(t.Context())
	if err != nil || len(entries) != 1 {
		t.Fatalf("%v, %v", entries, err)
	}
	for range 2 { // neither the first list nor a cached one is shared with the caller
		entries[0].PlayerID = "changed by the caller"
		checkLobby(t, uidA)
		entries, _ = LobbyList(t.Context())
	}

	changes := []struct {
		name   string
		expect func()
		change func() error
	}{
		{"upsert", func() {
			mock.ExpectQuery(reUserExists).WithArgs(uidB).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
			mock.ExpectExec(reInsPlayers).WillReturnResult(done)
			mock.ExpectExec(reInsLobby).WithArgs(uidB, true).WillReturnResult(done)
		}, func() error { return LobbyUpsert(t.Context(), uidB, true) }},
		{"remove", func() {
			mock.ExpectExec(reDelLobby).WithArgs(uidB).WillReturnResult(done)
		}, func() error { return LobbyRemove(t.Context(), uidB) }},
		{"reset", func() {
			mock.ExpectExec(`UPDATE players SET connected = false`).WillReturnResult(done)
			mock.ExpectExec(reDelLobby).WillReturnResult(done)
		}, ResetAllConnections},
	}
	for _, c := range changes {
		c.expect()
		if err := c.change(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows(uidA, uidB))
		checkLobby(t, uidA, uidB)
		checkLobby(t, uidA, uidB) // cached again
	}
}

func TestEmptyLobbyIsCached(t *testing.T) {
	mock := mockConn(t)
	mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows())
	checkLobby(t)
	checkLobby(t)
}

func TestLobbyListErrorsAreNotCached(t *testing.T) {
	mock := mockConn(t)
	mock.ExpectQuery(reLobby).WillReturnError(errDB)
	mock.ExpectQuery(reLobby).WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d"}).AddRow(uidA, "not a bool", time.Now(), 1500))
	mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows(uidA, uidB).RowError(1, errDB)) // half of the list
	for range 3 {
		if entries, err := LobbyList(t.Context()); err == nil {
			t.Errorf("lobby = %v, want an error", entries)
		}
	}
	mock.ExpectQuery(reLobby).WillReturnRows(lobbyRows(uidA, uidB))
	checkLobby(t, uidA, uidB)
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
			expect(mockConn(t))
			if LobbyUpsert(t.Context(), uidA, true) == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestInvalidIDsDoNotReachTheDatabase(t *testing.T) {
	mockConn(t) // any query fails the test
	ctx := t.Context()
	_, loadErr := LoadGame(ctx, "bad id")
	_, activeErr := GetActiveGameForPlayer(ctx, "bad")
	for name, err := range map[string]error{
		"load": loadErr, "active": activeErr,
		"upsert":  LobbyUpsert(ctx, "bad", true),
		"remove":  LobbyRemove(ctx, "bad"),
		"connect": UpdatePlayerConnected(ctx, "bad", true),
		"save":    SaveGame(ctx, &GameModel{ID: "bad id"}),
	} {
		if err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if ids, err := FilterFinishedGames(ctx, nil); ids != nil || err != nil {
		t.Errorf("no games: %v, %v", ids, err)
	}
}

func testGame() *GameModel {
	return &GameModel{
		ID: "game-1", CurrentPlayerID: uidA, AttackerID: uidA, DefenderID: uidB,
		Phase: gameLogic.PhaseAttack, TrumpCard: "AS", Deck: []string{"AS"},
		Players: []*PlayerModel{{ID: uidA, Hand: []string{"2H"}}, {ID: uidB, Hand: []string{"3H"}}},
	}
}

func TestSaveGameRollsBackOnError(t *testing.T) {
	steps := []string{reInsGame, reInsPlayers, reInsHands}
	for failing := range steps {
		t.Run(steps[failing], func(t *testing.T) {
			mock := mockConn(t)
			mock.ExpectBegin()
			for _, step := range steps[:failing] {
				mock.ExpectExec(step).WillReturnResult(done)
			}
			mock.ExpectExec(steps[failing]).WillReturnError(errDB)
			mock.ExpectRollback()
			if err := SaveGame(t.Context(), testGame()); !errors.Is(err, errDB) {
				t.Errorf("error = %v", err)
			}
		})
	}

	t.Run("begin", func(t *testing.T) {
		mockConn(t).ExpectBegin().WillReturnError(errDB)
		if err := SaveGame(t.Context(), testGame()); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("already finished", func(t *testing.T) {
		mock := mockConn(t)
		mock.ExpectBegin()
		mock.ExpectExec(reInsGame).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectRollback()
		if err := SaveGame(t.Context(), testGame()); !errors.Is(err, ErrGameFinished) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("extra step", func(t *testing.T) {
		mock := mockConn(t)
		mock.ExpectBegin()
		for _, step := range steps {
			mock.ExpectExec(step).WillReturnResult(done)
		}
		mock.ExpectRollback()
		if err := SaveGameWith(t.Context(), testGame(), func(*sql.Tx) error { return errDB }); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("commit", func(t *testing.T) {
		mock := mockConn(t)
		mock.ExpectBegin()
		for _, step := range steps {
			mock.ExpectExec(step).WillReturnResult(done)
		}
		mock.ExpectCommit().WillReturnError(errDB)
		if err := SaveGame(t.Context(), testGame()); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
	})
}

// gameRow returns a stored game; columns can be replaced by name.
func gameRow(change map[string]any) *sqlmock.Rows {
	columns := []string{"round", "current", "attacker", "defender", "phase", "trump", "deck", "pending", "discarded", "table", "last_attack", "last_defend", "winner", "finished", "created", "turn"}
	values := map[string]any{
		"round": 1, "current": uidA, "attacker": uidA, "defender": uidB, "phase": "attack", "trump": "AS",
		"deck": []byte(`["KD","AS"]`), "pending": []byte(`[]`), "discarded": []byte(`[]`), "table": []byte(`{}`),
		"winner": "", "finished": false, "created": time.Now(), "turn": time.Now(),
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

func handRows(hands ...string) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"player_id", "hand", "connected"})
	for i, hand := range hands {
		rows.AddRow([]string{uidA, uidB}[i], []byte(hand), true)
	}
	return rows
}

func TestLoadGameFillsMissingValues(t *testing.T) {
	mock := mockConn(t)
	mock.ExpectQuery(reLoadGame).WillReturnRows(gameRow(map[string]any{
		"attacker": nil, "defender": nil, "phase": nil, "trump": nil, "pending": nil, "discarded": nil, "table": nil, "created": nil, "turn": nil,
	}))
	mock.ExpectQuery(reLoadPlayers).WillReturnRows(handRows(`["2H"]`, `[]`))
	g, err := LoadGame(t.Context(), "game-1")
	if err != nil {
		t.Fatal(err)
	}
	if g.AttackerID != uidA || g.Phase != gameLogic.PhaseAttack || g.TrumpCard != "AS" || g.TableCards == nil ||
		g.StartTime.IsZero() || !g.TurnStartTime.IsZero() || len(g.Players) != 2 || g.Players[0].Hand[0] != "2H" {
		t.Errorf("game = %+v", g)
	}
}

func TestLoadGameErrors(t *testing.T) {
	bad := []byte(`{broken`)
	for name, change := range map[string]map[string]any{
		"deck": {"deck": bad}, "pending": {"pending": bad}, "discarded": {"discarded": bad}, "table": {"table": bad},
	} {
		t.Run(name, func(t *testing.T) {
			mockConn(t).ExpectQuery(reLoadGame).WillReturnRows(gameRow(change))
			if g, err := LoadGame(t.Context(), "game-1"); err == nil {
				t.Errorf("game = %+v, want an error", g)
			}
		})
	}
	t.Run("not found", func(t *testing.T) {
		mockConn(t).ExpectQuery(reLoadGame).WillReturnError(sql.ErrNoRows)
		if _, err := LoadGame(t.Context(), "game-1"); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("error = %v", err)
		}
	})
	for name, prepare := range map[string]func(q *sqlmock.ExpectedQuery){
		"players query":      func(q *sqlmock.ExpectedQuery) { q.WillReturnError(errDB) },
		"broken hand":        func(q *sqlmock.ExpectedQuery) { q.WillReturnRows(handRows(`{broken`)) },
		"impossible card":    func(q *sqlmock.ExpectedQuery) { q.WillReturnRows(handRows(`["99X"]`)) },
		"connection is lost": func(q *sqlmock.ExpectedQuery) { q.WillReturnRows(handRows(`[]`, `[]`).RowError(1, errDB)) },
	} {
		t.Run(name, func(t *testing.T) {
			mock := mockConn(t)
			mock.ExpectQuery(reLoadGame).WillReturnRows(gameRow(nil))
			prepare(mock.ExpectQuery(reLoadPlayers))
			if g, err := LoadGame(t.Context(), "game-1"); err == nil {
				t.Errorf("game = %+v, want an error", g)
			}
		})
	}
}

func TestGameLookupErrors(t *testing.T) {
	ctx := t.Context()
	lookups := map[string]func() error{
		`SELECT gp.game_id`:              func() error { _, err := GetActiveGameForPlayer(ctx, uidA); return err },
		`turn_start_time <=`:             func() error { _, err := GetExpiredGames(ctx, time.Now()); return err },
		`WHERE finished AND id`:          func() error { _, err := FilterFinishedGames(ctx, []string{"g"}); return err },
		`SELECT count`:                   func() error { _, err := CountActiveGames(ctx); return err },
		`UPDATE players SET connected =`: func() error { return UpdatePlayerConnected(ctx, uidA, true) },
	}
	for query, lookup := range lookups {
		mock := mockConn(t)
		if query == `UPDATE players SET connected =` {
			mock.ExpectExec(query).WillReturnError(errDB)
		} else {
			mock.ExpectQuery(query).WillReturnError(errDB)
		}
		if err := lookup(); !errors.Is(err, errDB) {
			t.Errorf("%s: error = %v", query, err)
		}
	}
	for _, query := range []string{`turn_start_time <=`, `WHERE finished AND id`} {
		mockConn(t).ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("a").AddRow("b").RowError(1, errDB))
		if err := lookups[query](); !errors.Is(err, errDB) { // an incomplete list must not be used
			t.Errorf("%s: error = %v", query, err)
		}
	}
}

func TestPrepareStatements(t *testing.T) {
	t.Run("not connected", func(t *testing.T) {
		mockConn(t)
		Conn = nil
		if PrepareStatements(t.Context()) == nil {
			t.Error("want an error")
		}
	})
	t.Run("failure closes the prepared ones", func(t *testing.T) {
		mock := mockConn(t)
		mock.ExpectPrepare(reLoadGame).WillBeClosed()
		mock.ExpectPrepare(reLoadPlayers).WillReturnError(errDB)
		if err := PrepareStatements(t.Context()); !errors.Is(err, errDB) {
			t.Errorf("error = %v", err)
		}
		if pstmts != (preparedStmts{}) {
			t.Error("some statements are left")
		}
	})
}

func TestQueryTimeout(t *testing.T) {
	old := DefaultQueryTimeout
	t.Cleanup(func() { InitQueryTimeout(old) })
	for set, want := range map[time.Duration]time.Duration{0: 10 * time.Second, time.Minute: time.Minute} {
		InitQueryTimeout(set)
		ctx, cancel := WithTimeout()
		deadline, ok := ctx.Deadline()
		cancel()
		if left := time.Until(deadline); !ok || left > want || left < want-5*time.Second {
			t.Errorf("timeout %v: %v left", set, left)
		}
	}
	parent, stop := context.WithCancel(context.Background())
	ctx, cancel := WithTimeoutFrom(parent)
	defer cancel()
	stop()
	if ctx.Err() == nil {
		t.Error("the query does not stop with its request")
	}
}
