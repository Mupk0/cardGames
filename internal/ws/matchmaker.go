package ws

import (
	"context"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/lobby"
	"github.com/Mupk0/cardsGo/internal/util"
)

// matchmakerInterval is how often waiting players are matched again. The allowed rating difference
// grows while they wait, so a pair may become possible without any event in the lobby.
const matchmakerInterval = 2 * time.Second

var matchmakerOnce sync.Once

// StartMatchmaker starts a background goroutine that periodically tries to match waiting players.
func StartMatchmaker() {
	matchmakerOnce.Do(func() {
		goBackground(func() { runMatchmaker(appCtx) })
		util.LogInfo("Matchmaker started")
	})
}

func runMatchmaker(ctx context.Context) {
	ticker := time.NewTicker(matchmakerInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			util.LogInfoContext(ctx, "Matchmaker stopped")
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
	goBackground(func() {
		// Small delay to ensure both players are fully connected
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
			startMatches(ctx)
		}
	})
}

// startMatches starts games for all suitable pairs in the lobby and notifies their players.
func startMatches(ctx context.Context) {
	gameIDs, err := lobby.TryStartGame()
	if err != nil {
		// Some games may have been started before the error: their players still must be notified.
		util.LogErrorContext(ctx, "Error trying to start game", err)
	}
	for _, gameID := range gameIDs {
		util.LogInfoContext(ctx, "Game started, notifying players", "game_id", gameID)
		gameState, err := db.LoadGame(ctx, gameID)
		if err != nil {
			util.LogErrorContext(ctx, "Error reloading game", err, "game_id", gameID)
			continue
		}
		if gameState.Finished {
			continue
		}
		sendNewGameEvent(ctx, gameState, gameID)
	}
	if len(gameIDs) > 0 {
		broadcastLobby(ctx)
	}
}
