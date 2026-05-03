-- Create game_players table to store player hands and scores for each game
-- This is a junction table that links games to players with game-specific data
CREATE TABLE IF NOT EXISTS game_players (
    game_id TEXT REFERENCES games(id) ON DELETE CASCADE,
    player_id TEXT REFERENCES players(id) ON DELETE CASCADE,
    hand JSONB DEFAULT '[]'::jsonb,
    score INTEGER DEFAULT 0,
    PRIMARY KEY (game_id, player_id)
);

-- Create index for faster lookups by game_id
CREATE INDEX IF NOT EXISTS idx_game_players_game_id ON game_players(game_id);

-- Create index for faster lookups by player_id
CREATE INDEX IF NOT EXISTS idx_game_players_player_id ON game_players(player_id);

