// Package lobby handles game lobby logic and game creation.
// It manages the database-backed lobby system where players can join,
// set ready status, and automatically start games when enough players are ready.
package lobby

import (
	"fmt"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gm "github.com/example/cardgame-backend/internal/game"
)

var (
	// startGameMutex prevents concurrent game starts
	startGameMutex sync.Mutex
)

const (
	// MaxRounds is not enforced, kept for compatibility
	MaxRounds = 0 // 0 means no limit
	// MinPlayersToStart is the minimum number of ready players required to start a game
	MinPlayersToStart = 2
	// MaxPlayersToStart is the maximum number of players for Durak (can be extended)
	MaxPlayersToStart = 6
	// TotalCardsInDeck is the total number of cards in a standard deck
	TotalCardsInDeck = 52
	// InitialCardsPerPlayer is the number of cards each player gets at the start
	InitialCardsPerPlayer = 5
)

// TryStartGame checks the database lobby for ready players and starts a game
// when at least MinPlayersToStart players are ready.
// Returns the game ID if a game was started, empty string if not enough players,
// or an error if something went wrong.
func TryStartGame() (string, error) {
	// Prevent concurrent game starts
	startGameMutex.Lock()
	defer startGameMutex.Unlock()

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

	// Generate and shuffle deck
	deck := gm.GenerateDeck()

	// Select trump suit (use first card, then remove it from deck)
	trumpSuit, deck := gm.SelectTrumpSuit(deck)

	// Create game model
	gmobj := &db.GameModel{
		ID:           gameID,
		MaxRounds:    MaxRounds,
		CurrentRound: 0,
		TrumpSuit:    trumpSuit,
		Phase:        "attack",
		Deck:         []string{}, // Will be set after dealing initial cards
	}

	// Deal initial 5 cards to each player
	deckIndex := 0
	for _, r := range ready {
		p := &db.PlayerModel{
			ID:        r.PlayerID,
			Hand:      make([]string, 0, InitialCardsPerPlayer),
			Score:     0,
			Connected: true,
		}

		// Deal 5 cards to this player
		for j := 0; j < InitialCardsPerPlayer && deckIndex < len(deck); j++ {
			p.Hand = append(p.Hand, deck[deckIndex])
			deckIndex++
		}

		gmobj.Players = append(gmobj.Players, p)
	}

	// Store remaining cards in the deck
	gmobj.Deck = deck[deckIndex:]

	// Set first player as attacker (current player)
	if len(gmobj.Players) > 0 {
		gmobj.CurrentPlayerID = gmobj.Players[0].ID
		gmobj.AttackerID = gmobj.Players[0].ID
		// Set second player as defender (if exists)
		if len(gmobj.Players) > 1 {
			gmobj.DefenderID = gmobj.Players[1].ID
		}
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
