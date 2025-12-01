package lobby

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gm "github.com/example/cardgame-backend/internal/game"
)

// TryStartGame checks lobby entries and starts a game when >=2 players ready
func TryStartGame() (string, error) {
	entries, err := db.LobbyList()
	if err != nil {
		return "", err
	}
	var ready []db.LobbyEntry
	maxRounds := 50
	for _, e := range entries {
		if e.Ready {
			ready = append(ready, e)
			if e.Rounds > maxRounds {
				maxRounds = e.Rounds
			}
		}
	}
	if len(ready) < 2 {
		return "", nil
	}

	// create game id
	gameID := fmt.Sprintf("game_%d", time.Now().UnixNano())
	// build GameModel
	gmobj := &db.GameModel{ID: gameID, MaxRounds: maxRounds}
	deck := gm.GenerateDeck()
	// simple deal 5 to each and persist
	for _, r := range ready {
		p := &db.PlayerModel{ID: r.PlayerID, Hand: []string{}}
		for i := 0; i < 5 && len(deck) > 0; i++ {
			p.Hand = append(p.Hand, deck[0])
			deck = deck[1:]
		}
		gmobj.Players = append(gmobj.Players, p)
	}
	if err := db.SaveGame(gmobj); err != nil {
		return "", err
	}

	// remove from lobby
	for _, r := range ready {
		db.LobbyRemove(r.PlayerID)
	}
	return gameID, nil
}

var (
	lobbyPlayers = make(map[string]bool)
	mu           sync.Mutex
)

// Добавляем игрока в лобби
func AddPlayer(playerID string) {
	mu.Lock()
	defer mu.Unlock()
	lobbyPlayers[playerID] = true
}

// Убираем игрока из лобби
func RemovePlayer(playerID string) {
	mu.Lock()
	defer mu.Unlock()
	delete(lobbyPlayers, playerID)
}

// Список игроков
func ListPlayers() []string {
	mu.Lock()
	defer mu.Unlock()
	players := make([]string, 0, len(lobbyPlayers))
	for p := range lobbyPlayers {
		players = append(players, p)
	}
	return players
}

// ===== Функция для API: создать игру =====
// TryStartGameForAPI adds player to in-memory lobby and creates a game if there are at least 2 players
func TryStartGameForAPI(playerID string) (string, error) {
	mu.Lock()
	defer mu.Unlock()

	// Add player to in-memory lobby if not already present
	if _, exists := lobbyPlayers[playerID]; !exists {
		lobbyPlayers[playerID] = true
	}

	// Need at least 2 players to start a game
	if len(lobbyPlayers) < 2 {
		return "", errors.New("недостаточно игроков для начала игры (нужно минимум 2)")
	}

	// Collect all players from lobby
	var players []string
	for p := range lobbyPlayers {
		players = append(players, p)
	}

	// Create game through internal/game
	gameID := gm.CreateGame(players)

	// Remove players from in-memory lobby
	for _, p := range players {
		delete(lobbyPlayers, p)
	}

	return gameID, nil
}
