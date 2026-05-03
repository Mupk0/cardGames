-- Add trump_card column to games table
-- The trump card is the last card in the deck and is visible on the board

ALTER TABLE games ADD COLUMN IF NOT EXISTS trump_card TEXT;

-- For existing games, inject trump_card based on the last card in the deck
-- This migration sets the trump_card for games that don't have it set yet
UPDATE games 
SET trump_card = (
    SELECT card 
    FROM jsonb_array_elements_text(deck::jsonb) WITH ORDINALITY AS t(card, ord)
    ORDER BY ord DESC
    LIMIT 1
)
WHERE trump_card IS NULL 
  AND deck IS NOT NULL 
  AND deck != '[]'::jsonb
  AND jsonb_array_length(deck) > 0;

