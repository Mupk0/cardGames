package lobby

import (
    "fmt"
    "github.com/example/cardgame-backend/internal/db"
    gm "github.com/example/cardgame-backend/internal/game"
    "time"
)

// TryStartGame checks lobby entries and starts a game when >=2 players ready
func TryStartGame() (string, error) {
    entries, err := db.LobbyList()
    if err != nil { return "", err }
    var ready []db.LobbyEntry
    maxRounds := 50
    for _, e := range entries {
        if e.Ready {
            ready = append(ready, e)
            if e.Rounds > maxRounds { maxRounds = e.Rounds }
        }
    }
    if len(ready) < 2 { return "", nil }

    // create game id
    gameID := fmt.Sprintf("game_%d", time.Now().UnixNano())
    // build GameModel
    gmobj := &db.GameModel{ID: gameID, MaxRounds: maxRounds}
    deck := gm.GenerateDeck()
    // simple deal 5 to each and persist
    for _, r := range ready {
        p := &db.PlayerModel{ID: r.PlayerID, Hand: []string{}}
        for i:=0;i<5 && len(deck)>0;i++ {
            p.Hand = append(p.Hand, deck[0]); deck = deck[1:]
        }
        gmobj.Players = append(gmobj.Players, p)
    }
    if err := db.SaveGame(gmobj); err != nil { return "", err }

    // remove from lobby
    for _, r := range ready {
        db.LobbyRemove(r.PlayerID)
    }
    return gameID, nil
}
