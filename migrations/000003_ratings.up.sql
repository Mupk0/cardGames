-- The rating of a player in every kind of game. No row means the initial rating and no games.
CREATE TABLE ratings (
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    rating INTEGER NOT NULL,
    wins INTEGER NOT NULL DEFAULT 0,
    losses INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, kind)
);

-- The rating until now was that of Durak. The old columns of users stay for the previous version of the server, but
-- nothing writes them any more.
INSERT INTO ratings (user_id, kind, rating, wins, losses)
SELECT id, 'durak', rating, wins, losses FROM users WHERE wins + losses > 0 OR rating <> 1500;
