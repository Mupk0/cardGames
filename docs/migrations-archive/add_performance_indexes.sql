-- Add performance indexes for frequently queried columns
-- This migration adds indexes to improve query performance for common operations

-- Index on games.finished for filtering active games
-- Used in: GetActiveGameForPlayer subquery (WHERE finished = false)
CREATE INDEX IF NOT EXISTS idx_games_finished ON games(finished) WHERE finished = false;

-- Composite index on game_players for faster lookups
-- Used in: GetActiveGameForPlayer (WHERE player_id = $1 AND game_id IN ...)
-- Used in: RemovePlayerFromGame (WHERE player_id = $1 AND game_id = $2)
CREATE INDEX IF NOT EXISTS idx_game_players_player_game ON game_players(player_id, game_id);

-- Index on lobby.ready for filtering ready players
-- Used in: TryStartGame (filtering ready players)
CREATE INDEX IF NOT EXISTS idx_lobby_ready ON lobby(ready) WHERE ready = true;

-- Index on players.connected for filtering connected/disconnected players
-- Used in: Connection status queries and cleanup operations
CREATE INDEX IF NOT EXISTS idx_players_connected ON players(connected) WHERE connected = true;

-- Index on games.attacker_id for finding games by attacker
-- May be useful for game state queries
CREATE INDEX IF NOT EXISTS idx_games_attacker_id ON games(attacker_id) WHERE attacker_id IS NOT NULL;

-- Index on games.defender_id for finding games by defender
-- May be useful for game state queries
CREATE INDEX IF NOT EXISTS idx_games_defender_id ON games(defender_id) WHERE defender_id IS NOT NULL;

