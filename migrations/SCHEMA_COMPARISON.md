# Database Schema Comparison

This document compares all migrations to ensure they work correctly when applied sequentially to a fresh database.

## Migration Order

1. `init.sql` - Base schema
2. `add_users.sql` - User authentication
3. `add_user_stats.sql` - User statistics
4. `add_durak_support.sql` - Durak game features
5. `add_deck.sql` - Deck storage
6. `add_pending_attacks.sql` - Pending attacks feature
7. `add_discarded_cards.sql` - Discarded cards tracking
8. `add_game_players.sql` - Game players table
9. `remove_max_rounds.sql` - Remove max rounds feature
10. `remove_unused_rounds.sql` - Remove unused rounds table
11. `add_performance_indexes.sql` - Performance indexes for frequently queried columns

## Final Schema After All Migrations

### Tables

#### `users`
- `id` TEXT PRIMARY KEY
- `username` TEXT UNIQUE NOT NULL
- `email` TEXT UNIQUE
- `password_hash` TEXT NOT NULL
- `wins` INTEGER DEFAULT 0 (from add_user_stats.sql)
- `losses` INTEGER DEFAULT 0 (from add_user_stats.sql)
- `created_at` TIMESTAMP DEFAULT now()
- `updated_at` TIMESTAMP DEFAULT now()

**Indexes:**
- `idx_users_username` on `username`
- `idx_users_email` on `email`
- `idx_users_wins` on `wins DESC`
- `idx_users_losses` on `losses DESC`

#### `players`
- `id` TEXT PRIMARY KEY
- `connected` BOOLEAN DEFAULT false
- `user_id` TEXT REFERENCES users(id) ON DELETE SET NULL (from add_users.sql)
- `created_at` TIMESTAMP DEFAULT now()
- `updated_at` TIMESTAMP DEFAULT now()

**Indexes:**
- `idx_players_user_id` on `user_id`
- `idx_players_connected` on `connected` WHERE connected = true (partial index)

#### `games`
- `id` TEXT PRIMARY KEY
- `current_round` INTEGER DEFAULT 0
- `current_player` TEXT
- `attacker_id` TEXT (from add_durak_support.sql)
- `defender_id` TEXT (from add_durak_support.sql)
- `phase` TEXT DEFAULT 'attack' (from add_durak_support.sql)
- `trump_suit` TEXT (from add_durak_support.sql)
- `deck` JSONB DEFAULT '[]'::jsonb (from add_deck.sql)
- `pending_attacks` JSONB DEFAULT '[]'::jsonb (from add_pending_attacks.sql)
- `discarded_cards` JSONB DEFAULT '[]'::jsonb (from add_discarded_cards.sql)
- `winner` TEXT
- `finished` BOOLEAN DEFAULT false
- `created_at` TIMESTAMP DEFAULT now()
- `updated_at` TIMESTAMP DEFAULT now()

**Indexes:**
- `idx_games_trump_suit` on `trump_suit`
- `idx_games_phase` on `phase`
- `idx_games_deck` on `deck` (GIN index)
- `idx_games_pending_attacks` on `pending_attacks` (GIN index)
- `idx_games_discarded_cards` on `discarded_cards` (GIN index)
- `idx_games_finished` on `finished` WHERE finished = false (partial index)
- `idx_games_attacker_id` on `attacker_id` WHERE attacker_id IS NOT NULL (partial index)
- `idx_games_defender_id` on `defender_id` WHERE defender_id IS NOT NULL (partial index)

#### `game_players`
- `game_id` TEXT REFERENCES games(id) ON DELETE CASCADE
- `player_id` TEXT REFERENCES players(id) ON DELETE CASCADE
- `hand` JSONB DEFAULT '[]'::jsonb
- `score` INTEGER DEFAULT 0
- PRIMARY KEY (game_id, player_id)

**Indexes:**
- `idx_game_players_game_id` on `game_id`
- `idx_game_players_player_id` on `player_id`
- `idx_game_players_player_game` on `(player_id, game_id)` (composite index)

#### `lobby`
- `player_id` TEXT PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE
- `ready` BOOLEAN DEFAULT false
- `updated_at` TIMESTAMP DEFAULT now()

**Indexes:**
- `idx_lobby_ready` on `ready` WHERE ready = true (partial index)

## Issues Found

### 1. Unused `rounds` Table
- **Status:** Created but never used
- **Impact:** Low - table exists but no code references it
- **Recommendation:** Optional - can be removed using `remove_unused_rounds.sql` migration
- **Note:** The `SaveRound()` function was removed from the codebase, so this table serves no purpose

### 2. Migration Order
- **Status:** ✅ Correct
- All migrations use `IF NOT EXISTS` or `ADD COLUMN IF NOT EXISTS`, so they're safe to run multiple times

### 3. Column Dependencies
- **Status:** ✅ All dependencies satisfied
- `add_users.sql` creates `users` table before adding `user_id` to `players`
- All other migrations add columns to existing tables

## Verification Checklist

- [x] All tables from `init.sql` are created
- [x] `users` table is created before `players.user_id` references it
- [x] All Durak-specific columns are added to `games` table
- [x] All indexes are created
- [x] All foreign key constraints are satisfied
- [x] Migration order is correct in Makefile
- [ ] `rounds` table should be removed (optional cleanup)

## Testing Fresh Database

To test on a fresh database:

```bash
# Drop and recreate database
dropdb cardgame
createdb cardgame

# Run all migrations
make migrate

# Verify schema
psql -U postgres -d cardgame -c "\d+ games"
psql -U postgres -d cardgame -c "\d+ players"
psql -U postgres -d cardgame -c "\d+ users"
psql -U postgres -d cardgame -c "\d+ game_players"
psql -U postgres -d cardgame -c "\d+ lobby"
```

## Performance Indexes

The `add_performance_indexes.sql` migration adds the following performance indexes:

1. **`idx_games_finished`** - Partial index on `games.finished` WHERE finished = false
   - Optimizes: `GetActiveGameForPlayer` subquery filtering active games
   
2. **`idx_game_players_player_game`** - Composite index on `(player_id, game_id)`
   - Optimizes: `GetActiveGameForPlayer` and `RemovePlayerFromGame` queries
   
3. **`idx_lobby_ready`** - Partial index on `lobby.ready` WHERE ready = true
   - Optimizes: `TryStartGame` filtering ready players
   
4. **`idx_players_connected`** - Partial index on `players.connected` WHERE connected = true
   - Optimizes: Connection status queries and cleanup operations
   
5. **`idx_games_attacker_id`** - Partial index on `games.attacker_id` WHERE attacker_id IS NOT NULL
   - Optimizes: Game state queries by attacker
   
6. **`idx_games_defender_id`** - Partial index on `games.defender_id` WHERE defender_id IS NOT NULL
   - Optimizes: Game state queries by defender

### Why Partial Indexes?

Partial indexes are used for boolean columns and nullable columns because:
- They only index rows that match the WHERE condition, reducing index size
- They improve query performance for the most common queries (e.g., finding active games)
- They reduce index maintenance overhead
