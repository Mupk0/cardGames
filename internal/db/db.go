package db

import (
    "database/sql"
    "encoding/json"
    "fmt"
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
    
    // Set connection pool settings
    Conn.SetMaxOpenConns(25)
    Conn.SetMaxIdleConns(5)
    Conn.SetConnMaxLifetime(5 * 60 * 1000000000) // 5 minutes
    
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
        handJSON, err := json.Marshal(p.Hand)
        if err != nil {
            return fmt.Errorf("marshal hand for player %s: %w", p.ID, err)
        }
        
        // Insert or update player, setting user_id to the same as id (since player ID = user ID for authenticated users)
        // This ensures the user_id column is set for statistics tracking
        _, err = tx.Exec(`
            INSERT INTO players (id, connected, user_id) VALUES ($1,$2,$3)
            ON CONFLICT (id) DO UPDATE SET 
                connected = EXCLUDED.connected,
                user_id = COALESCE(players.user_id, EXCLUDED.user_id)
        `, p.ID, p.Connected, p.ID)
        if err != nil {
            return fmt.Errorf("insert player %s: %w", p.ID, err)
        }

        _, err = tx.Exec(`
            INSERT INTO game_players (game_id, player_id, hand, score)
            VALUES ($1,$2,$3,$4)
            ON CONFLICT (game_id, player_id) DO UPDATE SET hand=$3, score=$4
        `, game.ID, p.ID, handJSON, p.Score)
        if err != nil {
            return fmt.Errorf("insert game_player %s: %w", p.ID, err)
        }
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
    if err != nil {
        return nil, fmt.Errorf("query game_players: %w", err)
    }
    defer rows.Close()
    
    for rows.Next() {
        var pid string
        var handJSON []byte
        var score int
        if err := rows.Scan(&pid, &handJSON, &score); err != nil {
            return nil, fmt.Errorf("scan game_player: %w", err)
        }
        
        var hand []string
        if err := json.Unmarshal(handJSON, &hand); err != nil {
            return nil, fmt.Errorf("unmarshal hand for player %s: %w", pid, err)
        }
        
        gm.Players = append(gm.Players, &PlayerModel{ID: pid, Hand: hand, Score: score})
    }
    
    if err := rows.Err(); err != nil {
        return nil, fmt.Errorf("rows error: %w", err)
    }
    
    return gm, nil
}

func SaveRound(gameID string, round int, tableCards map[string]string, winner string) error {
    b, err := json.Marshal(tableCards)
    if err != nil {
        return fmt.Errorf("marshal table_cards: %w", err)
    }
    
    _, err = Conn.Exec(`INSERT INTO rounds (game_id, round_number, table_cards, winner) VALUES ($1,$2,$3,$4)`, gameID, round, b, winner)
    if err != nil {
        return fmt.Errorf("insert round: %w", err)
    }
    
    return nil
}

type LobbyEntry struct {
    PlayerID string
    Ready    bool
    Rounds   int
}

func LobbyUpsert(playerID string, ready bool, rounds int) error {
    // First ensure the player exists in the players table
    // Set user_id to the same as id (since player ID = user ID for authenticated users)
    _, err := Conn.Exec(`
        INSERT INTO players (id, connected, user_id, updated_at)
        VALUES ($1, true, $2, now())
        ON CONFLICT (id) DO UPDATE SET 
            connected = true, 
            user_id = COALESCE(players.user_id, EXCLUDED.user_id),
            updated_at = now()
    `, playerID, playerID)
    if err != nil {
        return fmt.Errorf("ensure player exists: %w", err)
    }
    
    // Now insert/update in lobby
    _, err = Conn.Exec(`
        INSERT INTO lobby (player_id, ready, selected_rounds, updated_at)
        VALUES ($1,$2,$3, now())
        ON CONFLICT (player_id) DO UPDATE SET ready=$2, selected_rounds=$3, updated_at=now()
    `, playerID, ready, rounds)
    if err != nil {
        return fmt.Errorf("upsert lobby: %w", err)
    }
    
    return nil
}

func LobbyList() ([]LobbyEntry, error) {
    rows, err := Conn.Query(`SELECT player_id, ready, selected_rounds FROM lobby`)
    if err != nil {
        return nil, fmt.Errorf("query lobby: %w", err)
    }
    defer rows.Close()
    
    var res []LobbyEntry
    for rows.Next() {
        var e LobbyEntry
        if err := rows.Scan(&e.PlayerID, &e.Ready, &e.Rounds); err != nil {
            return nil, fmt.Errorf("scan lobby entry: %w", err)
        }
        res = append(res, e)
    }
    
    if err := rows.Err(); err != nil {
        return nil, fmt.Errorf("rows error: %w", err)
    }
    
    return res, nil
}

func LobbyRemove(playerID string) error {
    _, err := Conn.Exec(`DELETE FROM lobby WHERE player_id=$1`, playerID)
    return err
}

// ResetAllConnections sets all players' connected flag to false and clears the lobby
// This should be called on server startup to ensure a clean state
func ResetAllConnections() error {
    // Set all players' connected flag to false
    _, err := Conn.Exec(`UPDATE players SET connected = false, updated_at = now()`)
    if err != nil {
        return fmt.Errorf("failed to reset connected flags: %w", err)
    }
    
    // Clear the lobby
    _, err = Conn.Exec(`DELETE FROM lobby`)
    if err != nil {
        return fmt.Errorf("failed to clear lobby: %w", err)
    }
    
    log.Println("✅ Reset all player connections and cleared lobby")
    return nil
}
