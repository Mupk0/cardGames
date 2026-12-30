package lobby

import (
	"context"
	"time"

	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
)

// matchmakerInterval is how often waiting players are matched again. The allowed rating difference
// grows while they wait, so a pair may become possible without any event in the lobby.
const matchmakerInterval = 2 * time.Second

// StartMatchmaker starts a background goroutine that periodically tries to match waiting players.
// It also brings back the invites made before a restart.
func (s *Service) StartMatchmaker() {
	s.matchmakerOnce.Do(func() {
		s.loadInvites(s.tasks.Context())
		s.tasks.Go(func() { s.runMatchmaker(s.tasks.Context()) })
		util.LogInfo("Matchmaker started")
	})
}

func (s *Service) runMatchmaker(ctx context.Context) {
	ticker := time.NewTicker(matchmakerInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			util.LogInfoContext(ctx, "Matchmaker stopped")
			return
		case <-ticker.C:
			telemetry.Protect(ctx, "matchmaking", func() {
				s.closeExpiredInvites(ctx)
				s.retryInvites(ctx)
				s.startMatches(ctx)
				s.offerBot(ctx) // to those who still have no opponent
				s.closeStaleRematches(ctx)
			})
		}
	}
}

// startMatchesSoon matches players shortly after a lobby change. It does not depend on the connection
// that caused the change: the other player must be notified even if this one drops.
func (s *Service) startMatchesSoon() {
	ctx := s.tasks.Context()
	s.tasks.Go(func() {
		// Small delay to ensure both players are fully connected
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
			s.startMatches(ctx)
		}
	})
}

// startMatches starts games for all suitable pairs in the lobby and notifies their players. It does not
// wait for the notifications: the time of the first turn is already running, so the players of one game
// must not wait for the others, and a slow connection must not delay the next matches.
func (s *Service) startMatches(ctx context.Context) {
	gameIDs, err := s.TryStartGames()
	if err != nil {
		// Some games may have been started before the error: their players still must be notified.
		util.LogErrorContext(ctx, "Error trying to start game", err)
	}
	for _, gameID := range gameIDs {
		s.tasks.Go(func() { s.games.AnnounceNewGame(ctx, gameID) })
	}
	if len(gameIDs) > 0 {
		s.scheduleUpdate()
	}
}
