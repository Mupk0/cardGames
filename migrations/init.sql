CREATE TABLE IF NOT EXISTS games (
    id TEXT PRIMARY KEY,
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

CREATE TABLE IF NOT EXISTS lobby (
    player_id TEXT PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    ready BOOLEAN DEFAULT false,
    updated_at TIMESTAMP DEFAULT now()
);
