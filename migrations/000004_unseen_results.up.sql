-- With the default, the previous version of the server works after this migration too
ALTER TABLE game_players
    -- The game ended while the player had no connection. They are told when they return
    ADD COLUMN result_unseen BOOLEAN NOT NULL DEFAULT false;

CREATE INDEX idx_game_players_unseen ON game_players(player_id) WHERE result_unseen;
