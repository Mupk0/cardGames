package lobby

import (
	"context"
	"fmt"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/util"
)

// guestBotOfferDelay is instead of the usual delay if that is longer: there are fewer guests, and nothing keeps a new
// player waiting.
const guestBotOfferDelay = 15 * time.Second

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
		delay := s.botOfferDelay
		if e.Guest {
			delay = min(delay, guestBotOfferDelay)
		}
		if !e.Ready || time.Since(e.SearchStartedAt) < delay {
			continue
		}
		offers[e.PlayerID] = e.SearchStartedAt
		if !s.botOffers[e.PlayerID].Equal(e.SearchStartedAt) {
			s.conns.Send(ctx, e.PlayerID, message.BotOffer{Type: message.TypeBotOffer})
		}
	}
	s.botOffers = offers
}

// AcceptBot starts a game with the bot: of the given kind at once, or without a kind the one that the player looks
// for, if the bot has been offered. A game of a given kind replaces a search, an invite or a rematch.
func (s *Service) AcceptBot(ctx context.Context, playerID, kind string) {
	if kind != "" {
		if _, err := s.engines.Known(kind); err != nil {
			s.conns.SendError(ctx, playerID, err)
			return
		}
		if err := s.checkNoActiveGame(ctx, playerID); err != nil {
			s.conns.SendError(ctx, playerID, err)
			return
		}
		s.CancelInvite(ctx, playerID)
		s.DeclineRematch(ctx, playerID)
	}
	gameID, err := s.createBotGame(playerID, kind)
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

// createBotGame returns "" if the player is in a game, or if no kind is given and the bot has not been offered.
func (s *Service) createBotGame(playerID, kind string) (string, error) {
	s.startGameMutex.Lock() // no other opponent may be found in between
	defer s.startGameMutex.Unlock()
	ctx := context.Background() // games are started completely even during shutdown
	if kind == "" {
		var err error
		if kind, err = s.offeredKind(ctx, playerID); err != nil || kind == "" {
			return "", err
		}
	}
	if busy, err := s.anyPlayerHasActiveGame(ctx, playerID); err != nil || busy {
		return "", err
	}
	return s.startTwoPlayerGame(ctx, kind, playerID, db.BotID, false)
}

// offeredKind returns the game that the player looks for, or "" if they have not been offered the bot in this
// search. The caller must hold startGameMutex.
func (s *Service) offeredKind(ctx context.Context, playerID string) (string, error) {
	entries, err := s.repo.LobbyList(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get lobby list: %w", err)
	}
	for _, e := range entries {
		if e.PlayerID != playerID || !e.Ready {
			continue
		}
		if start, ok := s.botOffers[playerID]; ok && start.Equal(e.SearchStartedAt) {
			return e.Kind, nil
		}
	}
	return "", nil
}
