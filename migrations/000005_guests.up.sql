-- With the default, the previous version of the server works after this migration too
ALTER TABLE users
    -- Plays without an account: has no email and no password, and only the refresh token leads back to it
    ADD COLUMN is_guest BOOLEAN NOT NULL DEFAULT false;

-- The server looks for the guests who cannot come back
CREATE INDEX idx_users_guests ON users(id) WHERE is_guest;
