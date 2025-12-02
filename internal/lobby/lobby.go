// Package lobby handles game lobby logic and game creation.
// It manages the database-backed lobby system where players can join,
// set ready status, and automatically start games when enough players are ready.
package lobby

import (
	"fmt"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gm "github.com/example/cardgame-backend/internal/game"
)

const (
	// MaxRounds is the fixed number of rounds for all games
	MaxRounds = 50
	// MinPlayersToStart is the minimum number of ready players required to start a game
	MinPlayersToStart = 2
	// CardsPerPlayer is the number of cards dealt to each player at game start
	CardsPerPlayer = 5
)

// TryStartGame checks the database lobby for ready players and starts a game
// when at least MinPlayersToStart players are ready.
// Returns the game ID if a game was started, empty string if not enough players,
// or an error if something went wrong.
func TryStartGame() (string, error) {
	entries, err := db.LobbyList()
	if err != nil {
		return "", fmt.Errorf("failed to get lobby list: %w", err)
	}

	// Collect all ready players
	var ready []db.LobbyEntry
	for _, e := range entries {
		if e.Ready {
			ready = append(ready, e)
		}
	}

	// Need at least 2 ready players to start a game
	if len(ready) < MinPlayersToStart {
		return "", nil
	}

	// Generate game ID
	gameID := fmt.Sprintf("game_%d", time.Now().UnixNano())

	// Create game model
	gmobj := &db.GameModel{
		ID:           gameID,
		MaxRounds:    MaxRounds,
		CurrentRound: 0,
	}

	// Generate and shuffle deck
	deck := gm.GenerateDeck()

	// Deal cards to each ready player
	for _, r := range ready {
		p := &db.PlayerModel{
			ID:        r.PlayerID,
			Hand:      make([]string, 0, CardsPerPlayer),
			Score:     0,
			Connected: true,
		}

		// Deal 5 cards to each player
		for i := 0; i < CardsPerPlayer && len(deck) > 0; i++ {
			p.Hand = append(p.Hand, deck[0])
			deck = deck[1:]
		}

		gmobj.Players = append(gmobj.Players, p)
	}

	// Set first player as current player
	if len(gmobj.Players) > 0 {
		gmobj.CurrentPlayerID = gmobj.Players[0].ID
	}

	// Save game to database
	if err := db.SaveGame(gmobj); err != nil {
		return "", fmt.Errorf("failed to save game: %w", err)
	}

	// Remove players from lobby (they're now in a game)
	for _, r := range ready {
		if err := db.LobbyRemove(r.PlayerID); err != nil {
			// Log error but continue - game is already created
			fmt.Printf("Warning: failed to remove player %s from lobby: %v\n", r.PlayerID, err)
		}
	}

	return gameID, nil
}
