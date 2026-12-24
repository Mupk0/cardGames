//go:build integration

package play

import (
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/store"
	"github.com/google/uuid"
)

// Run with `make test-integration`: needs DATABASE_URL pointing to a migrated database.
func TestMain(m *testing.M) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		panic("DATABASE_URL is required for integration tests")
	}
	db.InitDB(dsn)
	os.Exit(m.Run())
}

var repo = store.Postgres{}

func createUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	username := "it_" + strings.ReplaceAll(id, "-", "")[:16]
	if _, err := db.Conn.Exec(`INSERT INTO users (id, username, password_hash) VALUES ($1, $2, 'x')`, id, username); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Conn.Exec(`DELETE FROM players WHERE id = $1`, id)
		_, _ = db.Conn.Exec(`DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

func loadStats(t *testing.T, userID string) (s stats) {
	t.Helper()
	if err := db.Conn.QueryRow(`SELECT wins, losses, rating FROM users WHERE id = $1`, userID).Scan(&s.wins, &s.losses, &s.rating); err != nil {
		t.Fatal(err)
	}
	return s
}

func deleteGame(gameID string) { _, _ = db.Conn.Exec(`DELETE FROM games WHERE id = $1`, gameID) }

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
	tx, err := db.Conn.Begin()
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
