// Package lobby handles game lobby logic and game creation.
// It manages the database-backed lobby system where players can join,
// set ready status, and automatically start games when enough players are ready.
package lobby

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/games"
	"github.com/Mupk0/cardsGo/internal/telemetry"
	"github.com/Mupk0/cardsGo/internal/util"
)

// MinPlayersToStart is the minimum number of ready players required to start a game
const MinPlayersToStart = 2

// TryStartGames pairs ready players who look for the same game by rating and wait time (1v1), starts one or more games,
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

		busy, err := s.anyPlayerHasActiveGame(ctx, pa.PlayerID, pb.PlayerID)
		if err != nil {
			return started, err
		}
		if busy {
			continue
		}

		gameID, err := s.startTwoPlayerGame(ctx, pa.Kind, pa.PlayerID, pb.PlayerID, games.Rated(pa.Kind))
		if err != nil {
			return started, err
		}
		started = append(started, gameID)
	}

	return started, nil
}

// anyPlayerHasActiveGame returns true if any of the players is already in a non-finished game.
// Every such player is removed from the lobby so they cannot be matched until the game ends.
func (s *Service) anyPlayerHasActiveGame(ctx context.Context, playerIDs ...string) (bool, error) {
	removed := false
	for _, pid := range playerIDs {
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

func (s *Service) startTwoPlayerGame(ctx context.Context, kind, playerA, playerB string, rated bool) (string, error) {
	players := []string{playerA, playerB}
	position, err := s.engines.New(kind, players)
	if err != nil {
		return "", fmt.Errorf("start a game: %w", err)
	}
	data, err := json.Marshal(position)
	if err != nil {
		return "", fmt.Errorf("start a game: %w", err)
	}
	now := time.Now().UTC()
	gameID := fmt.Sprintf("%d", now.UnixNano())
	gameState := &db.GameModel{
		ID: gameID, Kind: kind, PlayerIDs: players, Position: data, CurrentPlayerID: position.CurrentPlayer(),
		StartTime: now, TurnStartTime: now, Unrated: !rated,
	}

	if err := s.repo.CreateGame(ctx, gameState); err != nil {
		telemetry.SaveErrors.WithLabelValues(telemetry.SaveCreate).Inc()
		return "", fmt.Errorf("failed to save game: %w", err)
	}
	telemetry.GamesStarted.Inc()

	for _, pid := range players {
		if err := s.repo.LobbyRemove(ctx, pid); err != nil {
			util.LogError("Failed to remove a matched player from lobby", err, "player_id", pid)
		}
	}

	return gameID, nil
}
