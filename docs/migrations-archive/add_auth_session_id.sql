-- Monotonic session generation for single active login per account (JWT auth_sid).
ALTER TABLE users ADD COLUMN IF NOT EXISTS auth_session_id BIGINT NOT NULL DEFAULT 1;
