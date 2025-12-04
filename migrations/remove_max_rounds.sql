-- Remove max_rounds column from games table
ALTER TABLE games DROP COLUMN IF EXISTS max_rounds;

-- Remove selected_rounds column from lobby table
ALTER TABLE lobby DROP COLUMN IF EXISTS selected_rounds;

-- Drop rounds table (unused)
DROP TABLE IF EXISTS rounds CASCADE;

