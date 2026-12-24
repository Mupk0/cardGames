package ws

import (
	"context"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/lobby"
	"github.com/example/cardgame-backend/internal/util"
)

// matchmakerInterval is how often waiting players are matched again. The allowed rating difference
// grows while they wait, so a pair may become possible without any event in the lobby.
const matchmakerInterval = 2 * time.Second

var matchmakerOnce sync.Once

// StartMatchmaker starts a background goroutine that periodically tries to match waiting players.
func StartMatchmaker() {
	matchmakerOnce.Do(func() {
		go runMatchmaker(appCtx)
		util.LogInfo("Matchmaker started")
	})
}

func runMatchmaker(ctx context.Context) {
	ticker := time.NewTicker(matchmakerInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			util.LogInfo("Matchmaker stopped")
			return
		case <-ticker.C:
			startMatches(ctx)
		}
	}
}

// startMatchesSoon matches players shortly after a lobby change. It does not depend on the connection
// that caused the change: the other player must be notified even if this one drops.
func startMatchesSoon() {
	ctx := appCtx
	go func() {
		// Small delay to ensure both players are fully connected
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
			startMatches(ctx)
		}
	}()
}

// startMatches starts games for all suitable pairs in the lobby and notifies their players.
func startMatches(ctx context.Context) {
	gameIDs, err := lobby.TryStartGame()
	if err != nil {
		// Some games may have been started before the error: their players still must be notified.
		util.LogError("Error trying to start game", err)
	}
	for _, gameID := range gameIDs {
		util.LogInfo("Game started, notifying players", "game_id", gameID)
		gameState, err := db.LoadGame(ctx, gameID)
		if err != nil {
			util.LogError("Error reloading game", err, "game_id", gameID)
			continue
		}
		if gameState.Finished {
			continue
		}
		ensureGameStateInitialized(gameID, gameState)
		sendNewGameEvent(ctx, gameState, gameID)
	}
	if len(gameIDs) > 0 {
		broadcastLobby(ctx)
	}
}
