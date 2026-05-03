-- Baseline schema (squashed from legacy incremental migrations).

CREATE TABLE users (
    id TEXT PRIMARY KEY,
    username TEXT UNIQUE NOT NULL,
    email TEXT UNIQUE,
    password_hash TEXT NOT NULL,
    wins INTEGER DEFAULT 0,
    losses INTEGER DEFAULT 0,
    auth_session_id BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMP DEFAULT now(),
    updated_at TIMESTAMP DEFAULT now()
);

CREATE TABLE players (
    id TEXT PRIMARY KEY,
    connected BOOLEAN DEFAULT false,
    user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT now(),
    updated_at TIMESTAMP DEFAULT now()
);

CREATE TABLE games (
    id TEXT PRIMARY KEY,
    current_round INTEGER DEFAULT 0,
    current_player TEXT,
    winner TEXT,
    finished BOOLEAN DEFAULT false,
    trump_suit TEXT,
    attacker_id TEXT,
    defender_id TEXT,
    phase TEXT DEFAULT 'attack',
    deck JSONB DEFAULT '[]'::jsonb,
    pending_attacks JSONB DEFAULT '[]'::jsonb,
    discarded_cards JSONB DEFAULT '[]'::jsonb,
    table_cards JSONB DEFAULT '{}'::jsonb,
    last_defend_attack TEXT,
    last_defend_card TEXT,
    turn_start_time TIMESTAMP,
    trump_card TEXT,
    created_at TIMESTAMP DEFAULT now(),
    updated_at TIMESTAMP DEFAULT now()
);

CREATE TABLE lobby (
    player_id TEXT PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    ready BOOLEAN DEFAULT false,
    updated_at TIMESTAMP DEFAULT now()
);

CREATE TABLE game_players (
    game_id TEXT REFERENCES games(id) ON DELETE CASCADE,
    player_id TEXT REFERENCES players(id) ON DELETE CASCADE,
    hand JSONB DEFAULT '[]'::jsonb,
    score INTEGER DEFAULT 0,
    PRIMARY KEY (game_id, player_id)
);

CREATE TABLE refresh_tokens (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP DEFAULT now()
);

CREATE INDEX idx_users_username ON users(username);
CREATE INDEX idx_users_email ON users(email);
CREATE INDEX idx_users_wins ON users(wins DESC);
CREATE INDEX idx_users_losses ON users(losses DESC);
CREATE INDEX idx_players_user_id ON players(user_id);
CREATE INDEX idx_game_players_game_id ON game_players(game_id);
CREATE INDEX idx_game_players_player_id ON game_players(player_id);
CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_tokens_expires_at ON refresh_tokens(expires_at);
CREATE INDEX idx_games_trump_suit ON games(trump_suit);
CREATE INDEX idx_games_phase ON games(phase);
CREATE INDEX idx_games_deck ON games USING gin(deck);
CREATE INDEX idx_games_pending_attacks ON games USING gin(pending_attacks);
CREATE INDEX idx_games_discarded_cards ON games USING gin(discarded_cards);
CREATE INDEX idx_games_finished ON games(finished) WHERE finished = false;
CREATE INDEX idx_game_players_player_game ON game_players(player_id, game_id);
CREATE INDEX idx_lobby_ready ON lobby(ready) WHERE ready = true;
CREATE INDEX idx_players_connected ON players(connected) WHERE connected = true;
CREATE INDEX idx_games_attacker_id ON games(attacker_id) WHERE attacker_id IS NOT NULL;
CREATE INDEX idx_games_defender_id ON games(defender_id) WHERE defender_id IS NOT NULL;
CREATE INDEX idx_games_id_finished_true ON games(id) WHERE finished = true;
CREATE INDEX idx_games_active_id ON games(id) WHERE finished = false;
CREATE INDEX idx_game_players_player_covering ON game_players(player_id) INCLUDE (game_id);
CREATE INDEX idx_lobby_ready_player ON lobby(ready, player_id) WHERE ready = true;
