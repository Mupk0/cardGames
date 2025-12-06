-- Add turn start time tracking
ALTER TABLE games ADD COLUMN IF NOT EXISTS turn_start_time TIMESTAMP;

