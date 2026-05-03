-- Add deck column to games table to store remaining cards
ALTER TABLE games ADD COLUMN IF NOT EXISTS deck JSONB DEFAULT '[]'::jsonb;

-- Create index for deck queries
CREATE INDEX IF NOT EXISTS idx_games_deck ON games USING gin(deck);