//go:build integration

package play

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/store"
	"github.com/Mupk0/cardsGo/internal/store/storetest"
	"github.com/google/uuid"
)

// Run with `make test-integration`: needs DATABASE_URL pointing to a migrated database.
func TestMain(m *testing.M) {
	var err error
	testDB, err = db.Open(context.Background(), os.Getenv("DATABASE_URL"), db.Options{MaxOpenConns: 25, MaxIdleConns: 25})
	if err != nil {
		panic(err)
	}
	testAccounts = auth.NewAccounts(testDB, 0)
	repo = store.NewPostgres(testDB, testAccounts)
	svc = newTestService()
	os.Exit(m.Run())
}

var (
	testDB       *db.DB
	testAccounts *auth.Accounts
	repo         *store.Postgres
)

func createUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	username := "it_" + strings.ReplaceAll(id, "-", "")[:16]
	if _, err := testDB.Conn().Exec(`INSERT INTO users (id, username, password_hash) VALUES ($1, $2, 'x')`, id, username); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testDB.Conn().Exec(`DELETE FROM players WHERE id = $1`, id)
		_, _ = testDB.Conn().Exec(`DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

func loadStats(t *testing.T, userID string) (s stats) {
	t.Helper()
	if err := testDB.Conn().QueryRow(`SELECT wins, losses, rating FROM users WHERE id = $1`, userID).Scan(&s.wins, &s.losses, &s.rating); err != nil {
		t.Fatal(err)
	}
	return s
}

func deleteGame(gameID string) { _, _ = testDB.Conn().Exec(`DELETE FROM games WHERE id = $1`, gameID) }

func loadEvents(t *testing.T, gameID string) (events []storetest.Event) {
	t.Helper()
	rows, err := testDB.Conn().Query(`SELECT seq, action, player_id, details, position FROM game_events WHERE game_id = $1 ORDER BY seq`, gameID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var seq int
		var e storetest.Event
		var details, position []byte
		if err := rows.Scan(&seq, &e.Action, &e.PlayerID, &details, &position); err != nil {
			t.Fatal(err)
		}
		if seq != len(events)+1 {
			t.Errorf("event %d has the number %d", len(events)+1, seq)
		}
		e.Details, e.Position = details, position
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return events
}

// blockSaves makes every attempt to save the game wait until release is called; reading still works.
func blockSaves(t *testing.T, gameID string) (release func()) {
	t.Helper()
	return holdLock(t, `SELECT 1 FROM games WHERE id = $1 FOR UPDATE`, gameID)
}

// blockFinishedQuery makes the query for finished games wait until release is called.
func blockFinishedQuery(t *testing.T) (release func()) {
	t.Helper()
	return holdLock(t, `LOCK TABLE games IN ACCESS EXCLUSIVE MODE`)
}

func holdLock(t *testing.T, query string, args ...any) (release func()) {
	t.Helper()
	tx, err := testDB.Conn().Begin()
	if err != nil {
		t.Fatal(err)
	}
	release = sync.OnceFunc(func() { _ = tx.Rollback() })
	t.Cleanup(release)
	if _, err := tx.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
	return release
}

func makeUnrated(t *testing.T, gameID string) {
	t.Helper()
	if _, err := testDB.Conn().Exec(`UPDATE games SET rated = false WHERE id = $1`, gameID); err != nil {
		t.Fatal(err)
	}
}
