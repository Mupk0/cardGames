-- Add pending_attacks column to games table
-- This stores cards selected by the attacker but not yet committed to the board
ALTER TABLE games ADD COLUMN IF NOT EXISTS pending_attacks JSONB DEFAULT '[]'::jsonb;
CREATE INDEX IF NOT EXISTS idx_games_pending_attacks ON games USING GIN (pending_attacks);

