-- Query optimization: composite / covering indexes and partial indexes for hot paths
-- Safe to run multiple times (IF NOT EXISTS)

-- Finished games: cleanup + metrics (SELECT id FROM games WHERE finished = true)
CREATE INDEX IF NOT EXISTS idx_games_id_finished_true ON games(id) WHERE finished = true;

-- Active games listing (SELECT id FROM games WHERE finished = false)
CREATE INDEX IF NOT EXISTS idx_games_active_id ON games(id) WHERE finished = false;

-- Covering index: active game lookup by player (player_id filter + game_id for join / return)
CREATE INDEX IF NOT EXISTS idx_game_players_player_covering ON game_players(player_id) INCLUDE (game_id);

-- Ready lobby matchmaking: filter ready=true (TryStartGame scans ready players)
CREATE INDEX IF NOT EXISTS idx_lobby_ready_player ON lobby(ready, player_id) WHERE ready = true;
