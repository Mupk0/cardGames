// Package ws provides cleanup and metrics for game state management.
package ws

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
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
	gameStates.Lock()
	defer gameStates.Unlock()

	activeCount := 0
	finishedCount := 0
	totalSize := int64(0)

	// Check each game state to estimate memory usage
	for _, gs := range gameStates.states {
		if gs == nil {
			continue
		}

		// Estimate memory: map overhead + string slices
		// Rough estimate: 100 bytes base + 10 bytes per card + 50 bytes per key-value pair
		gs.Lock()
		estimatedSize := int64(100)
		estimatedSize += int64(len(gs.pendingAttacks) * 10)
		estimatedSize += int64(len(gs.attackCards) * 50)
		gs.Unlock()

		totalSize += estimatedSize
		// We'll update finished count below by checking database
		activeCount++
	}

	// Get actual finished games from database to accurately count
	ctx, cancel := db.WithTimeout()
	defer cancel()
	finishedGameIDs, err := getFinishedGames(ctx)
	if err == nil {
		finishedCount = 0
		for _, gameID := range finishedGameIDs {
			if _, exists := gameStates.states[gameID]; exists {
				finishedCount++
				if activeCount > 0 {
					activeCount-- // Adjust active count
				}
			}
		}
	} else {
		// If we can't query database, we can't accurately determine finished games
		// So we'll just report what we have in memory
		util.LogWarn("Could not query finished games for metrics", "error", err)
	}

	return GameStateMetrics{
		ActiveGamesCount:   activeCount,
		FinishedGamesCount: finishedCount,
		TotalGamesCount:    len(gameStates.states),
		MemoryUsageBytes:   totalSize,
	}
}

// getFinishedGames retrieves all finished game IDs from the database
func getFinishedGames(ctx context.Context) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT id FROM games WHERE finished = true`)
	if err != nil {
		return nil, fmt.Errorf("get finished games: query: %w", err)
	}
	defer rows.Close()

	var gameIDs []string
	for rows.Next() {
		var gameID string
		if err := rows.Scan(&gameID); err != nil {
			util.LogWarn("Error scanning finished game ID", "error", err)
			continue
		}
		gameIDs = append(gameIDs, gameID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get finished games: rows error: %w", err)
	}

	return gameIDs, nil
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
	go runGameStateCleanup()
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

	// Get all finished game IDs from database
	finishedGameIDs, err := getFinishedGames(ctx)
	if err != nil {
		util.LogWarn("Error getting finished games for cleanup", "error", err)
		return
	}

	if len(finishedGameIDs) == 0 {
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
		util.LogInfo("Cleaned up finished games from memory", "removed_count", removedCount, "total_finished", len(finishedGameIDs))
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

