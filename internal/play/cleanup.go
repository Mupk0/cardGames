package play

import (
	"context"
	"maps"
	"runtime"
	"slices"
	"time"

	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
)

// GameStateMetrics holds metrics about game state memory usage
type GameStateMetrics struct {
	ActiveGamesCount   int // Number of active (non-finished) games in memory
	FinishedGamesCount int // Number of finished games still in memory
	TotalGamesCount    int // Total number of games in memory
}

// Metrics returns current metrics about game state memory usage
func (s *Service) Metrics() GameStateMetrics {
	gameIDs := slices.Collect(maps.Keys(s.snapshotGameStates()))
	metrics := GameStateMetrics{TotalGamesCount: len(gameIDs)}

	ctx := context.Background()
	finished, err := s.repo.FilterFinishedGames(ctx, gameIDs)
	if err != nil {
		// Report all games in memory as active
		util.LogWarnContext(ctx, "Could not query finished games for metrics", "error", err)
	}
	metrics.FinishedGamesCount = len(finished)
	metrics.ActiveGamesCount = metrics.TotalGamesCount - metrics.FinishedGamesCount
	return metrics
}

// snapshotGameStates copies the map of in-memory states. Never query the database while holding the
// gameStates lock: every action in every game needs it.
func (s *Service) snapshotGameStates() map[string]*GameState {
	s.states.Lock()
	defer s.states.Unlock()
	return maps.Clone(s.states.byID)
}

// StartCleanup starts a background goroutine that periodically cleans up finished games
// from memory. This prevents memory leaks from accumulating finished game states.
func (s *Service) StartCleanup() {
	s.cleanupOnce.Do(func() {
		s.tasks.Go(s.runGameStateCleanup)
		util.LogInfo("Game state cleanup started")
	})
}

// runGameStateCleanup periodically checks for finished games and removes them from memory
func (s *Service) runGameStateCleanup() {
	cleanup := func() {
		telemetry.Protect(context.Background(), "game state cleanup", func() {
			s.cleanupFinishedGames()
			s.logGameStateMetrics()
		})
	}
	cleanup() // immediately on startup

	// Then run periodically
	ticker := time.NewTicker(5 * time.Minute) // Check every 5 minutes
	defer ticker.Stop()

	for {
		select {
		case <-s.tasks.Context().Done():
			util.LogInfo("Game state cleanup stopped")
			return
		case <-ticker.C:
			cleanup()
		}
	}
}

// cleanupFinishedGames removes finished games from memory
func (s *Service) cleanupFinishedGames() {
	ctx := context.Background()

	gameIDs := slices.Collect(maps.Keys(s.snapshotGameStates()))
	finishedGameIDs, err := s.repo.FilterFinishedGames(ctx, gameIDs)
	if err != nil {
		util.LogWarnContext(ctx, "Error getting finished games for cleanup", "error", err)
		return
	}

	// Remove finished games from memory
	s.states.Lock()
	removedCount := 0
	for _, gameID := range finishedGameIDs {
		if _, exists := s.states.byID[gameID]; exists {
			s.forgetGame(gameID)
			removedCount++
		}
	}
	s.states.Unlock()

	if removedCount > 0 {
		util.LogInfoContext(ctx, "Cleaned up finished games from memory", "removed_count", removedCount)
	}
}

// logGameStateMetrics logs current game state metrics
func (s *Service) logGameStateMetrics() {
	metrics := s.Metrics()

	// Get runtime memory stats
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	util.LogInfo("Game state metrics",
		"active_games", metrics.ActiveGamesCount,
		"finished_games_in_memory", metrics.FinishedGamesCount,
		"total_games_in_memory", metrics.TotalGamesCount,
		"runtime_alloc_mb", m.Alloc/(1024*1024),
		"runtime_sys_mb", m.Sys/(1024*1024),
		"runtime_num_gc", m.NumGC,
	)
}
