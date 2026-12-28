package lobby

import (
	"context"
	"fmt"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/util"
)

// offerBot offers a game with the bot to the players who have searched for long enough, once in every search.
// Refusing needs no answer: the search goes on anyway.
func (s *Service) offerBot(ctx context.Context) {
	if s.botOfferDelay <= 0 {
		return
	}
	s.startGameMutex.Lock()
	defer s.startGameMutex.Unlock()
	entries, err := s.repo.LobbyList(ctx)
	if err != nil {
		util.LogWarnContext(ctx, "Error loading the lobby to offer the bot", "error", err)
		return
	}
	offers := make(map[string]time.Time) // without those who no longer search
	for _, e := range entries {
		if !e.Ready || time.Since(e.SearchStartedAt) < s.botOfferDelay {
			continue
		}
		offers[e.PlayerID] = e.SearchStartedAt
		if !s.botOffers[e.PlayerID].Equal(e.SearchStartedAt) {
			s.conns.Send(ctx, e.PlayerID, message.BotOffer{Type: message.TypeBotOffer})
		}
	}
	s.botOffers = offers
}

// AcceptBot starts the game that the player looks for with the bot, if it has been offered.
func (s *Service) AcceptBot(ctx context.Context, playerID string) {
	gameID, err := s.createBotGame(playerID)
	if err != nil {
		util.LogErrorContext(ctx, "Error starting a game with the bot", err, "player_id", playerID)
	}
	if gameID != "" {
		s.tasks.Go(func() { s.games.AnnounceNewGame(s.tasks.Context(), gameID) })
		s.scheduleUpdate()
		return
	}
	// An opponent may have been found at the same moment. Then the player is learning about that game.
	if activeID, activeErr := s.repo.GetActiveGameForPlayer(ctx, playerID); err == nil && activeErr == nil && activeID != "" {
		return
	}
	s.conns.SendError(ctx, playerID, apperr.New(apperr.BotUnavailable, "A game with the bot cannot start now"))
}

// createBotGame returns "" if the player does not search or has not been offered the bot.
func (s *Service) createBotGame(playerID string) (string, error) {
	s.startGameMutex.Lock() // no other opponent may be found in between
	defer s.startGameMutex.Unlock()
	ctx := context.Background() // games are started completely even during shutdown
	entries, err := s.repo.LobbyList(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get lobby list: %w", err)
	}
	offered, kind := false, ""
	for _, e := range entries {
		if e.PlayerID == playerID && e.Ready {
			kind = e.Kind
			start, ok := s.botOffers[playerID]
			offered = ok && start.Equal(e.SearchStartedAt)
		}
	}
	if !offered {
		return "", nil
	}
	if busy, err := s.anyPlayerHasActiveGame(ctx, playerID); err != nil || busy {
		return "", err
	}
	return s.startTwoPlayerGame(ctx, kind, playerID, db.BotID, false)
}
