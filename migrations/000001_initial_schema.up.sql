CREATE TABLE users (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    -- In lower case. The registration requires it; accounts made in another way may have none
    email TEXT UNIQUE,
    password_hash TEXT NOT NULL,
    wins INTEGER NOT NULL DEFAULT 0,
    losses INTEGER NOT NULL DEFAULT 0,
    -- The same default as internal/rating.DefaultRating
    rating INTEGER NOT NULL DEFAULT 1500,
    -- Access tokens of another session are not valid
    auth_session_id BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE refresh_tokens (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_tokens_expires_at ON refresh_tokens(expires_at);

-- Links for a new password. A user has only the latest one; it is deleted when it is used.
CREATE TABLE password_resets (
    user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL
);

-- The id is the same as users.id. The row stays when the account is deleted, so that opponents keep their history.
CREATE TABLE players (
    id TEXT PRIMARY KEY,
    user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_players_user_id ON players(user_id);

CREATE TABLE lobby (
    player_id TEXT PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    ready BOOLEAN NOT NULL DEFAULT false,
    search_started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Links for a game with a friend. A row is deleted when the game starts, or the invite is cancelled or expires.
CREATE TABLE invites (
    code TEXT PRIMARY KEY,
    host_id TEXT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    -- Who has opened the link and waits for the host
    guest_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE games (
    id TEXT PRIMARY KEY,
    -- Which game is played, for example 'durak'
    kind TEXT NOT NULL,
    -- Everything the rules depend on, with the hands. Only the rules of this kind understand it
    position JSONB NOT NULL,
    -- Games with a friend do not change the rating, wins and losses: a second account would raise them easily
    rated BOOLEAN NOT NULL DEFAULT true,
    current_player TEXT NOT NULL,
    turn_start_time TIMESTAMPTZ,
    finished BOOLEAN NOT NULL DEFAULT false,
    -- The loser (the durak); empty for a draw and in an unfinished game
    winner TEXT NOT NULL DEFAULT '',
    finish_reason TEXT,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_games_active_id ON games(id) WHERE finished = false;

CREATE TABLE game_players (
    game_id TEXT REFERENCES games(id) ON DELETE CASCADE,
    player_id TEXT REFERENCES players(id) ON DELETE CASCADE,
    -- Written together with the result of the game
    rating_before INTEGER,
    rating_after INTEGER,
    PRIMARY KEY (game_id, player_id)
);

CREATE INDEX idx_game_players_player_game ON game_players(player_id, game_id);

-- Everything that has happened in a game, to look for errors and analyse games. The server only writes it.
CREATE TABLE game_events (
    game_id TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL,
    -- 'start', the command of a player, 'timeout' when the server moved for them, 'give_up' or 'missed_turns'
    action TEXT NOT NULL,
    -- Whose action it is; empty for the start
    player_id TEXT NOT NULL DEFAULT '',
    -- The fields of the command, or what the server has done on a timeout
    details JSONB,
    -- games.position after the action, with the hands: never send it to players
    position JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (game_id, seq)
);
