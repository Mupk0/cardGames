package game

import (
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

func GenerateDeck() []string {
	suits := []string{"S", "H", "D", "C"}
	values := []string{"A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"}
	deck := []string{}
	for _, s := range suits {
		for _, v := range values {
			deck = append(deck, v+s)
		}
	}
	rand.Seed(time.Now().UnixNano())
	rand.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	return deck
}

// EvaluateRound returns winner playerID (by highest card value)
func EvaluateRound(table map[string]string) string {
	if len(table) == 0 {
		return ""
	}
	order := map[string]int{"2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7, "8": 8, "9": 9, "10": 10, "J": 11, "Q": 12, "K": 13, "A": 14}
	var winner string
	max := 0
	for pid, card := range table {
		// card like "10S" or "AS"
		val := strings.TrimRight(card, "SHDC")
		if order[val] > max {
			max = order[val]
			winner = pid
		}
	}
	return winner
}

type Game struct {
	ID      string
	Players []string
	// Здесь можно хранить колоду, карты игроков, раунд и т.д.
}

var (
	games = make(map[string]*Game)
	mu    sync.Mutex
)

func CreateGame(playerIDs []string) string {
	mu.Lock()
	defer mu.Unlock()

	id := uuid.New().String()
	g := &Game{
		ID:      id,
		Players: playerIDs,
	}
	games[id] = g
	return id
}

// Получение состояния игры (для API)
func GetGame(gameID string) *Game {
	mu.Lock()
	defer mu.Unlock()
	return games[gameID]
}
