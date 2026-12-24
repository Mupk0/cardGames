-- Every refresh looks the token up by its hash.
CREATE UNIQUE INDEX idx_refresh_tokens_token_hash ON refresh_tokens(token_hash);

-- Not used by any query, but updated on every move.
DROP INDEX IF EXISTS idx_games_deck;
DROP INDEX IF EXISTS idx_games_pending_attacks;
DROP INDEX IF EXISTS idx_games_discarded_cards;
DROP INDEX IF EXISTS idx_games_phase;
DROP INDEX IF EXISTS idx_games_trump_suit;
DROP INDEX IF EXISTS idx_games_attacker_id;
DROP INDEX IF EXISTS idx_games_defender_id;

-- Not used by any query.
DROP INDEX IF EXISTS idx_users_wins;
DROP INDEX IF EXISTS idx_users_losses;
DROP INDEX IF EXISTS idx_players_connected;
DROP INDEX IF EXISTS idx_lobby_ready;
DROP INDEX IF EXISTS idx_lobby_ready_player;

-- Duplicates of UNIQUE constraints and primary keys.
DROP INDEX IF EXISTS idx_users_username;
DROP INDEX IF EXISTS idx_users_email;
DROP INDEX IF EXISTS idx_games_id_finished_true;
DROP INDEX IF EXISTS idx_game_players_game_id;

-- Duplicate of idx_games_active_id.
DROP INDEX IF EXISTS idx_games_finished;

-- Duplicates of idx_game_players_player_game (player_id, game_id).
DROP INDEX IF EXISTS idx_game_players_player_id;
DROP INDEX IF EXISTS idx_game_players_player_covering;
