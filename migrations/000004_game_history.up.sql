-- The history of a player shows when and why a game has ended, and how it has changed the rating.
ALTER TABLE games
    ADD COLUMN finished_at TIMESTAMPTZ,
    ADD COLUMN finish_reason TEXT;

ALTER TABLE game_players
    ADD COLUMN rating_before INTEGER,
    ADD COLUMN rating_after INTEGER;

-- A finished game is never changed, so its last change is the end. The reason and ratings are unknown.
UPDATE games SET finished_at = updated_at WHERE finished;
