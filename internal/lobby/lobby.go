// Package lobby handles game lobby logic and game creation.
// It manages the database-backed lobby system where players can join,
// set ready status, and automatically start games when enough players are ready.
package lobby

import (
	"context"
	"fmt"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	gm "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/telemetry"
	"github.com/Mupk0/cardsGo/internal/util"
)

const (
	// MinPlayersToStart is the minimum number of ready players required to start a game
	MinPlayersToStart = 2
	// InitialCardsPerPlayer is the number of cards each player gets at the start
	InitialCardsPerPlayer = gm.MinHandSize
)

// TryStartGames pairs ready players by rating and wait time (1v1), starts one or more games,
// and returns all new game IDs (empty slice if no match was possible).
func (s *Service) TryStartGames() ([]string, error) {
	s.startGameMutex.Lock()
	defer s.startGameMutex.Unlock()

	ctx := context.Background() // games are started completely even during shutdown

	var started []string
	now := time.Now()

	for {
		entries, err := s.repo.LobbyList(ctx)
		if err != nil {
			return started, fmt.Errorf("failed to get lobby list: %w", err)
		}

		var ready []db.LobbyEntry
		for _, e := range entries {
			if e.Ready {
				ready = append(ready, e)
			}
		}
		if len(ready) < MinPlayersToStart {
			break
		}

		pa, pb, ok := pickMatchPair(ready, now)
		if !ok {
			break
		}

		busy, err := s.eitherPlayerHasActiveGame(ctx, pa.PlayerID, pb.PlayerID)
		if err != nil {
			return started, err
		}
		if busy {
			continue
		}

		gameID, err := s.startTwoPlayerGame(ctx, pa.PlayerID, pb.PlayerID, true)
		if err != nil {
			return started, err
		}
		started = append(started, gameID)
	}

	return started, nil
}

// eitherPlayerHasActiveGame returns true if any of the two players is already in a non-finished game.
// Every such player is removed from the lobby so they cannot be matched until the game ends.
func (s *Service) eitherPlayerHasActiveGame(ctx context.Context, playerA, playerB string) (bool, error) {
	removed := false
	for _, pid := range []string{playerA, playerB} {
		gid, err := s.repo.GetActiveGameForPlayer(ctx, pid)
		if err != nil {
			return false, fmt.Errorf("active game check (playerID=%s): %w", pid, err)
		}
		if gid == "" {
			continue
		}
		util.LogWarn("Player in lobby already has an active game; removing from lobby", "player_id", pid, "game_id", gid)
		if err := s.repo.LobbyRemove(ctx, pid); err != nil {
			util.LogError("Failed to remove busy player from lobby", err, "player_id", pid)
		}
		removed = true
	}
	return removed, nil
}

func (s *Service) startTwoPlayerGame(ctx context.Context, playerA, playerB string, rated bool) (string, error) {
	gameID := fmt.Sprintf("%d", time.Now().UnixNano())

	deck := gm.GenerateDeck()
	trumpCard, deck := gm.SelectTrumpCard(deck)

	nowUTC := time.Now().UTC()
	gameState := &db.GameModel{
		ID:             gameID,
		CurrentRound:   0,
		TrumpCard:      trumpCard,
		Phase:          gm.PhaseAttack,
		Deck:           []string{},
		DiscardedCards: []string{},
		StartTime:      nowUTC,
		TurnStartTime:  nowUTC,
		Unrated:        !rated,
	}

	readyOrder := []string{playerA, playerB}
	deckIndex := 0
	for _, pid := range readyOrder {
		p := &db.PlayerModel{
			ID:   pid,
			Hand: make([]string, 0, InitialCardsPerPlayer),
		}
		for j := 0; j < InitialCardsPerPlayer && deckIndex < len(deck); j++ {
			p.Hand = append(p.Hand, deck[deckIndex])
			deckIndex++
		}
		gameState.Players = append(gameState.Players, p)
	}
	gameState.Deck = deck[deckIndex:]

	hands := make([]gm.Player, len(gameState.Players))
	for i, p := range gameState.Players {
		hands[i] = gm.Player{ID: p.ID, Hand: p.Hand}
	}
	gameState.AttackerID, gameState.DefenderID = playerA, playerB
	if gm.FirstAttacker(hands, trumpCard) == playerB {
		gameState.AttackerID, gameState.DefenderID = playerB, playerA
	}
	gameState.CurrentPlayerID = gameState.AttackerID

	if err := s.repo.CreateGame(ctx, gameState); err != nil {
		return "", fmt.Errorf("failed to save game: %w", err)
	}
	telemetry.GamesStarted.Inc()

	for _, pid := range readyOrder {
		if err := s.repo.LobbyRemove(ctx, pid); err != nil {
			util.LogError("Failed to remove a matched player from lobby", err, "player_id", pid)
		}
	}

	return gameID, nil
}
