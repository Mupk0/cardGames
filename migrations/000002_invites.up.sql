-- Links for a game with a friend. A row is deleted when the game starts, or the invite is cancelled or expires.
CREATE TABLE invites (
    code TEXT PRIMARY KEY,
    host_id TEXT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    -- Who has opened the link and waits for the host
    guest_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

-- Games with a friend do not change the rating, wins and losses: a second account would raise them easily
ALTER TABLE games ADD COLUMN rated BOOLEAN NOT NULL DEFAULT true;
