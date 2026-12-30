//go:build !integration

package play

import (
	"testing"

	"github.com/Mupk0/cardGames/internal/store/storetest"
)

// The tests of this package run without a database by default and against PostgreSQL with -tags integration.
var repo = storetest.NewMemory()

func createUser(*testing.T) string { return repo.AddUser(1500) }

func loadStatsIn(t *testing.T, kind, userID string) stats {
	t.Helper()
	u, err := repo.User(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	s := u.StatsIn(kind)
	return stats{s.Wins, s.Losses, s.Rating}
}

func deleteGame(string) {}

func loadEvents(_ *testing.T, gameID string) []storetest.Event { return repo.Events(gameID) }

// blockSaves makes every attempt to save the game wait until release is called; reading still works.
func blockSaves(t *testing.T, gameID string) (release func()) {
	release = repo.BlockSaves(gameID)
	t.Cleanup(release)
	return release
}

// blockFinishedQuery makes the query for finished games wait until release is called.
func blockFinishedQuery(t *testing.T) (release func()) {
	release = repo.BlockFinishedQuery()
	t.Cleanup(release)
	return release
}

func makeUnrated(t *testing.T, gameID string) {
	t.Helper()
	g := loadGame(t, gameID)
	g.Unrated = true
	saveGame(t, g)
}
