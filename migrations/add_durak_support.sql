-- Add Durak game support: trump suit and game phase tracking
ALTER TABLE games ADD COLUMN IF NOT EXISTS trump_suit TEXT;
ALTER TABLE games ADD COLUMN IF NOT EXISTS attacker_id TEXT;
ALTER TABLE games ADD COLUMN IF NOT EXISTS defender_id TEXT;
ALTER TABLE games ADD COLUMN IF NOT EXISTS phase TEXT DEFAULT 'attack'; -- 'attack', 'defend', 'pickup'

-- Create index for faster queries
CREATE INDEX IF NOT EXISTS idx_games_trump_suit ON games(trump_suit);
CREATE INDEX IF NOT EXISTS idx_games_phase ON games(phase);

