-- Add discarded_cards column to games table
-- This stores cards that have been successfully defended and removed from play
ALTER TABLE games ADD COLUMN IF NOT EXISTS discarded_cards JSONB DEFAULT '[]'::jsonb;
CREATE INDEX IF NOT EXISTS idx_games_discarded_cards ON games USING GIN (discarded_cards);

