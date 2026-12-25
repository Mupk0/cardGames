ALTER TABLE game_players
    DROP COLUMN IF EXISTS rating_after,
    DROP COLUMN IF EXISTS rating_before;

ALTER TABLE games
    DROP COLUMN IF EXISTS finish_reason,
    DROP COLUMN IF EXISTS finished_at;
