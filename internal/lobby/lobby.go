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
	// MinPlayersToStart is the minimum number of ready players required to start a game
	MinPlayersToStart = 2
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

	// Create context for database operations
	ctx, cancel := db.WithTimeout()
	defer cancel()

	entries, err := db.LobbyList(ctx)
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
	gameID := fmt.Sprintf("%d", time.Now().UnixNano())

	// Generate and shuffle deck
	deck := gm.GenerateDeck()

	// Select trump card (use last card in deck as trump card, keep it in deck)
	trumpCard, deck := gm.SelectTrumpCard(deck)

	// Create game model
	// Set StartTime to current UTC time for accurate elapsed time calculation
	nowUTC := time.Now().UTC()
	gameState := &db.GameModel{
		ID:             gameID,
		CurrentRound:   0,
		TrumpCard:      trumpCard,
		Phase:          gm.PhaseAttack,
		Deck:           []string{}, // Will be set after dealing initial cards
		DiscardedCards: []string{}, // Initialize empty discarded cards
		StartTime:      nowUTC,     // Set creation time in UTC
		TurnStartTime:  nowUTC,     // Set turn start time in UTC (first player's turn starts now)
	}

	// Deal initial 5 cards to each player
	// The last card in the deck is the trump card - don't deal it
	availableCards := len(deck) - 1
	deckIndex := 0
	for _, r := range ready {
		p := &db.PlayerModel{
			ID:        r.PlayerID,
			Hand:      make([]string, 0, InitialCardsPerPlayer),
			Connected: true,
		}

		// Deal 5 cards to this player (but not the last card which is the trump card)
		for j := 0; j < InitialCardsPerPlayer && deckIndex < availableCards; j++ {
			p.Hand = append(p.Hand, deck[deckIndex])
			deckIndex++
		}

		gameState.Players = append(gameState.Players, p)
	}

	// Store remaining cards in the deck (including the trump card as the last card)
	gameState.Deck = deck[deckIndex:]

	// Set first player as attacker (current player)
	if len(gameState.Players) > 0 {
		gameState.CurrentPlayerID = gameState.Players[0].ID
		gameState.AttackerID = gameState.Players[0].ID
		// Set second player as defender (if exists)
		if len(gameState.Players) > 1 {
			gameState.DefenderID = gameState.Players[1].ID
		}
	}

	// Save game to database
	if err := db.SaveGame(ctx, gameState); err != nil {
		return "", fmt.Errorf("failed to save game: %w", err)
	}

	// Remove players from lobby (they're now in a game)
	for _, r := range ready {
		if err := db.LobbyRemove(ctx, r.PlayerID); err != nil {
			// Log error but continue - game is already created
			// Note: Using fmt.Printf here because util package would create circular dependency
			// This is acceptable for a warning that doesn't affect game creation
			fmt.Printf("Warning: failed to remove player %s from lobby: %v\n", r.PlayerID, err)
		}
	}

	return gameID, nil
}
