// Package ws provides cleanup and metrics for game state management.
package ws

import (
	"maps"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/util"
)

var (
	cleanupRunning bool
	cleanupMutex   sync.Mutex
)

// GameStateMetrics holds metrics about game state memory usage
type GameStateMetrics struct {
	ActiveGamesCount   int   // Number of active (non-finished) games in memory
	FinishedGamesCount int   // Number of finished games still in memory
	TotalGamesCount    int   // Total number of games in memory
	MemoryUsageBytes   int64 // Estimated memory usage in bytes
}

// GetGameStateMetrics returns current metrics about game state memory usage
func GetGameStateMetrics() GameStateMetrics {
	states := snapshotGameStates()
	metrics := GameStateMetrics{TotalGamesCount: len(states)}
	gameIDs := make([]string, 0, len(states))
	for gameID, gs := range states {
		gameIDs = append(gameIDs, gameID)

		// Estimate memory: map overhead + string slices
		// Rough estimate: 100 bytes base + 10 bytes per card + 50 bytes per key-value pair
		gs.Lock()
		metrics.MemoryUsageBytes += int64(100 + len(gs.pendingAttacks)*10 + len(gs.attackCards)*50)
		gs.Unlock()
	}

	ctx, cancel := db.WithTimeout()
	defer cancel()
	finished, err := db.FilterFinishedGames(ctx, gameIDs)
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
func snapshotGameStates() map[string]*GameState {
	gameStates.Lock()
	defer gameStates.Unlock()
	return maps.Clone(gameStates.states)
}

// StartGameStateCleanup starts a background goroutine that periodically cleans up finished games
// from memory. This prevents memory leaks from accumulating finished game states.
func StartGameStateCleanup() {
	cleanupMutex.Lock()
	defer cleanupMutex.Unlock()

	if cleanupRunning {
		util.LogWarn("Game state cleanup is already running")
		return
	}

	cleanupRunning = true
	goBackground(runGameStateCleanup)
	util.LogInfo("Game state cleanup started")
}

// runGameStateCleanup periodically checks for finished games and removes them from memory
func runGameStateCleanup() {
	// Run cleanup immediately on startup
	cleanupFinishedGames()
	logGameStateMetrics()

	// Then run periodically
	ticker := time.NewTicker(5 * time.Minute) // Check every 5 minutes
	defer ticker.Stop()

	for {
		select {
		case <-appCtx.Done():
			util.LogInfo("Game state cleanup stopped")
			return
		case <-ticker.C:
			cleanupFinishedGames()
			logGameStateMetrics()
		}
	}
}

// cleanupFinishedGames removes finished games from memory
func cleanupFinishedGames() {
	ctx, cancel := db.WithTimeout()
	defer cancel()

	gameIDs := slices.Collect(maps.Keys(snapshotGameStates()))
	finishedGameIDs, err := db.FilterFinishedGames(ctx, gameIDs)
	if err != nil {
		util.LogWarnContext(ctx, "Error getting finished games for cleanup", "error", err)
		return
	}

	// Remove finished games from memory
	gameStates.Lock()
	removedCount := 0
	for _, gameID := range finishedGameIDs {
		if _, exists := gameStates.states[gameID]; exists {
			delete(gameStates.states, gameID)
			removedCount++
		}
	}
	gameStates.Unlock()

	if removedCount > 0 {
		util.LogInfoContext(ctx, "Cleaned up finished games from memory", "removed_count", removedCount)
	}
}

// logGameStateMetrics logs current game state metrics
func logGameStateMetrics() {
	metrics := GetGameStateMetrics()

	// Get runtime memory stats
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	util.LogInfo("Game state metrics",
		"active_games", metrics.ActiveGamesCount,
		"finished_games_in_memory", metrics.FinishedGamesCount,
		"total_games_in_memory", metrics.TotalGamesCount,
		"estimated_memory_bytes", metrics.MemoryUsageBytes,
		"estimated_memory_kb", metrics.MemoryUsageBytes/1024,
		"runtime_alloc_mb", m.Alloc/(1024*1024),
		"runtime_sys_mb", m.Sys/(1024*1024),
		"runtime_num_gc", m.NumGC,
	)
}
