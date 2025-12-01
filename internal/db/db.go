package db

import (
    "database/sql"
    "encoding/json"
    "log"

    _ "github.com/lib/pq"
)

var Conn *sql.DB

func InitDB(dsn string) {
    var err error
    Conn, err = sql.Open("postgres", dsn)
    if err != nil {
        log.Fatalf("db open: %v", err)
    }
    if err = Conn.Ping(); err != nil {
        log.Fatalf("db ping: %v", err)
    }
    log.Println("Connected to Postgres")
}

// Models duplicated locally to avoid circular imports between packages.
// Consider moving to internal/model package if needed.
type PlayerModel struct {
    ID        string
    Hand      []string
    Score     int
    Connected bool
}

type GameModel struct {
    ID              string
    Players         []*PlayerModel
    MaxRounds       int
    CurrentRound    int
    CurrentPlayerID string
    WinnerID        string
    Finished        bool
}

// SaveGame saves game state and players hands/scores
func SaveGame(game *GameModel) error {
    tx, err := Conn.Begin()
    if err != nil { return err }
    defer tx.Rollback()

    _, err = tx.Exec(`
        INSERT INTO games (id, max_rounds, current_round, current_player, winner, finished)
        VALUES ($1,$2,$3,$4,$5,$6)
        ON CONFLICT (id) DO UPDATE SET
          max_rounds = EXCLUDED.max_rounds,
          current_round = EXCLUDED.current_round,
          current_player = EXCLUDED.current_player,
          winner = EXCLUDED.winner,
          finished = EXCLUDED.finished,
          updated_at = now()
    `, game.ID, game.MaxRounds, game.CurrentRound, game.CurrentPlayerID, game.WinnerID, game.Finished)
    if err != nil { return err }

    for _, p := range game.Players {
        handJSON, _ := json.Marshal(p.Hand)
        _, err = tx.Exec(`
            INSERT INTO players (id, connected) VALUES ($1,$2)
            ON CONFLICT (id) DO NOTHING
        `, p.ID, p.Connected)
        if err != nil { return err }

        _, err = tx.Exec(`
            INSERT INTO game_players (game_id, player_id, hand, score)
            VALUES ($1,$2,$3,$4)
            ON CONFLICT (game_id, player_id) DO UPDATE SET hand=$3, score=$4
        `, game.ID, p.ID, handJSON, p.Score)
        if err != nil { return err }
    }

    return tx.Commit()
}

func LoadGame(gameID string) (*GameModel, error) {
    gm := &GameModel{ID: gameID}
    row := Conn.QueryRow(`SELECT max_rounds, current_round, current_player, winner, finished FROM games WHERE id=$1`, gameID)
    if err := row.Scan(&gm.MaxRounds, &gm.CurrentRound, &gm.CurrentPlayerID, &gm.WinnerID, &gm.Finished); err != nil {
        return nil, err
    }

    rows, err := Conn.Query(`SELECT player_id, hand, score FROM game_players WHERE game_id=$1`, gameID)
    if err != nil { return nil, err }
    defer rows.Close()
    for rows.Next() {
        var pid string
        var handJSON []byte
        var score int
        rows.Scan(&pid, &handJSON, &score)
        var hand []string
        json.Unmarshal(handJSON, &hand)
        gm.Players = append(gm.Players, &PlayerModel{ID: pid, Hand: hand, Score: score})
    }
    return gm, nil
}

func SaveRound(gameID string, round int, tableCards map[string]string, winner string) error {
    b, _ := json.Marshal(tableCards)
    _, err := Conn.Exec(`INSERT INTO rounds (game_id, round_number, table_cards, winner) VALUES ($1,$2,$3,$4)`, gameID, round, b, winner)
    return err
}

type LobbyEntry struct {
    PlayerID string
    Ready    bool
    Rounds   int
}

func LobbyUpsert(playerID string, ready bool, rounds int) error {
    _, err := Conn.Exec(`
        INSERT INTO lobby (player_id, ready, selected_rounds, updated_at)
        VALUES ($1,$2,$3, now())
        ON CONFLICT (player_id) DO UPDATE SET ready=$2, selected_rounds=$3, updated_at=now()
    `, playerID, ready, rounds)
    return err
}

func LobbyList() ([]LobbyEntry, error) {
    rows, err := Conn.Query(`SELECT player_id, ready, selected_rounds FROM lobby`)
    if err != nil { return nil, err }
    defer rows.Close()
    var res []LobbyEntry
    for rows.Next() {
        var e LobbyEntry
        rows.Scan(&e.PlayerID, &e.Ready, &e.Rounds)
        res = append(res, e)
    }
    return res, nil
}

func LobbyRemove(playerID string) error {
    _, err := Conn.Exec(`DELETE FROM lobby WHERE player_id=$1`, playerID)
    return err
}
