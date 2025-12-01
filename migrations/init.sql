CREATE TABLE IF NOT EXISTS games (
    id TEXT PRIMARY KEY,
    max_rounds INTEGER,
    current_round INTEGER DEFAULT 0,
    current_player TEXT,
    winner TEXT,
    finished BOOLEAN DEFAULT false,
    created_at TIMESTAMP DEFAULT now(),
    updated_at TIMESTAMP DEFAULT now()
);

CREATE TABLE IF NOT EXISTS players (
    id TEXT PRIMARY KEY,
    connected BOOLEAN DEFAULT false,
    created_at TIMESTAMP DEFAULT now(),
    updated_at TIMESTAMP DEFAULT now()
);

CREATE TABLE IF NOT EXISTS game_players (
    game_id TEXT REFERENCES games(id) ON DELETE CASCADE,
    player_id TEXT REFERENCES players(id) ON DELETE CASCADE,
    hand JSONB DEFAULT '[]'::jsonb,
    score INTEGER DEFAULT 0,
    PRIMARY KEY (game_id, player_id)
);

CREATE TABLE IF NOT EXISTS rounds (
    id SERIAL PRIMARY KEY,
    game_id TEXT REFERENCES games(id) ON DELETE CASCADE,
    round_number INTEGER,
    table_cards JSONB,
    winner TEXT,
    created_at TIMESTAMP DEFAULT now()
);

CREATE TABLE IF NOT EXISTS lobby (
    player_id TEXT PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    ready BOOLEAN DEFAULT false,
    selected_rounds INTEGER DEFAULT 50,
    updated_at TIMESTAMP DEFAULT now()
);
