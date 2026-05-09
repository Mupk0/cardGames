// Package lobby handles game lobby logic and game creation.
// It manages the database-backed lobby system where players can join,
// set ready status, and automatically start games when enough players are ready.
package lobby

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gm "github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/util"
)

var (
	// startGameMutex prevents concurrent game starts
	startGameMutex sync.Mutex
)

const (
	// MinPlayersToStart is the minimum number of ready players required to start a game
	MinPlayersToStart = 2
	// InitialCardsPerPlayer is the number of cards each player gets at the start
	InitialCardsPerPlayer = 5
)

// TryStartGame pairs ready players by rating and wait time (1v1), starts one or more games,
// and returns all new game IDs (empty slice if no match was possible).
func TryStartGame() ([]string, error) {
	startGameMutex.Lock()
	defer startGameMutex.Unlock()

	ctx, cancel := db.WithTimeout()
	defer cancel()

	var started []string
	now := time.Now()

	for {
		entries, err := db.LobbyList(ctx)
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

		busy, err := eitherPlayerHasActiveGame(ctx, pa.PlayerID, pb.PlayerID)
		if err != nil {
			return started, err
		}
		if busy {
			continue
		}

		gameID, err := startTwoPlayerGame(ctx, pa.PlayerID, pb.PlayerID)
		if err != nil {
			return started, err
		}
		started = append(started, gameID)
	}

	return started, nil
}

// eitherPlayerHasActiveGame returns true if any of the two players is already in a non-finished game.
// Every such player is removed from the lobby so they cannot be matched until the game ends.
func eitherPlayerHasActiveGame(ctx context.Context, playerA, playerB string) (bool, error) {
	removed := false
	for _, pid := range []string{playerA, playerB} {
		gid, err := db.GetActiveGameForPlayer(ctx, pid)
		if err != nil {
			return false, fmt.Errorf("active game check (playerID=%s): %w", pid, err)
		}
		if gid == "" {
			continue
		}
		util.LogWarn("Player in lobby already has an active game; removing from lobby", "player_id", pid, "game_id", gid)
		if err := db.LobbyRemove(ctx, pid); err != nil {
			util.LogError("Failed to remove busy player from lobby", err, "player_id", pid)
		}
		removed = true
	}
	return removed, nil
}

func startTwoPlayerGame(ctx context.Context, playerA, playerB string) (string, error) {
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
	}

	readyOrder := []string{playerA, playerB}
	deckIndex := 0
	for _, pid := range readyOrder {
		p := &db.PlayerModel{
			ID:        pid,
			Hand:      make([]string, 0, InitialCardsPerPlayer),
			Connected: true,
		}
		for j := 0; j < InitialCardsPerPlayer && deckIndex < len(deck); j++ {
			p.Hand = append(p.Hand, deck[deckIndex])
			deckIndex++
		}
		gameState.Players = append(gameState.Players, p)
	}
	gameState.Deck = deck[deckIndex:]

	if len(gameState.Players) > 0 {
		gameState.CurrentPlayerID = gameState.Players[0].ID
		gameState.AttackerID = gameState.Players[0].ID
		if len(gameState.Players) > 1 {
			gameState.DefenderID = gameState.Players[1].ID
		}
	}

	if err := db.SaveGame(ctx, gameState); err != nil {
		return "", fmt.Errorf("failed to save game: %w", err)
	}

	for _, pid := range readyOrder {
		if err := db.LobbyRemove(ctx, pid); err != nil {
			fmt.Printf("Warning: failed to remove player %s from lobby: %v\n", pid, err)
		}
	}

	return gameID, nil
}
