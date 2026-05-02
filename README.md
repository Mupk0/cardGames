# Card Game Backend (Go + PostgreSQL)

A multiplayer Durak card game backend built with Go, featuring WebSocket support for real-time gameplay, JWT authentication, and performance optimizations.

## Features

- 🎮 **Durak Card Game** - Full implementation of the Russian card game Durak
- 🔌 **WebSocket Support** - Real-time bidirectional communication
- 🔐 **JWT Authentication** - Secure user registration and login
- 📊 **PostgreSQL Database** - Persistent game state and user statistics
- 🎯 **Matchmaking System** - Automatic game matching when 2 players search
- 🃏 **Game Mechanics** - Attack/defend phases, trump suit, card pickup
- ⚡ **Performance Optimized** - Caching, batched DB updates, optimized serialization
- 🛡️ **Security Features** - CORS, rate limiting, input validation, query timeouts
- 📈 **Structured Logging** - JSON/text logging with context
- 🏥 **Health Checks** - Database and connection monitoring

## Prerequisites

- Go 1.20 or higher
- PostgreSQL 12 or higher
- Git

## Quick Start

### 1. Install PostgreSQL

**macOS (Homebrew):**
```bash
brew install postgresql@15
brew services start postgresql@15
```

**Ubuntu/Debian:**
```bash
sudo apt-get update
sudo apt-get install postgresql postgresql-contrib
sudo systemctl start postgresql
```

**Windows:**
Download and install from [PostgreSQL Downloads](https://www.postgresql.org/download/windows/)

### 2. Setup Database

**macOS/Linux:**
```bash
./setup.sh
```

**Windows:**
```powershell
.\setup.ps1
```

**Manual Setup:**
```bash
# Create database
createdb cardgame

# Run migrations
psql -U postgres -d cardgame -f migrations/init.sql
```

### 3. Configure Environment (Optional)

Copy `.env.example` to `.env` and adjust if needed:
```bash
cp .env.example .env
```

Default configuration:
- Database: `postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable`
- Server: `0.0.0.0:8080`

### 4. Run the Server

**Development mode:**
```bash
go run ./cmd/server
```

**Production build:**
```bash
go build -o server ./cmd/server
./server
```

The server will start on `http://localhost:8080`

## API Endpoints

### Authentication (REST - Public)

- `POST /api/register` - Register a new user
  ```json
  {
    "username": "player1",
    "email": "player1@example.com",  // optional
    "password": "password123"
  }
  ```
  Returns: `{ "status": "ok", "data": { "token": "...", "user_id": "...", "username": "..." } }`

- `POST /api/login` - Login with username and password
  ```json
  {
    "username": "player1",
    "password": "password123"
  }
  ```
  Returns: `{ "status": "ok", "data": { "token": "...", "user_id": "...", "username": "..." } }`

### WebSocket (All Game Operations)

- `ws://localhost:8080/ws?token=JWT_TOKEN` - Connect to game server (authenticated)
- `ws://localhost:8080/ws?player_id=YOUR_ID` - Connect to game server (legacy, for backward compatibility)

**WebSocket Messages:**

**Client → Server:**
- `{"type": "set_ready", "ready": true}` - Set ready status in lobby (join/leave search)
- `{"type": "get_user_info"}` - Get current user information (username, wins, losses)
- `{"type": "get_active_game"}` - Get active game ID if player has an active game
- `{"type": "get_game_state", "game_id": "game_123"}` - Request game state
- `{"type": "play_card", "card": "AS", "attack_card": "KH"}` - Play a card (attack_card required for defense)
- `{"type": "end_turn"}` - End attacker's turn (commit pending attacks)
- `{"type": "pickup"}` - Defender picks up all cards from board
- `{"type": "give_up"}` - Player surrenders the game
- `{"type": "leave_lobby"}` - Leave the lobby

**Server → Client:**
- `{"type": "user_info", "data": {...}}` - User information response
  ```json
  {
    "type": "user_info",
    "data": {
      "user_id": "...",
      "username": "...",
      "wins": 5,
      "losses": 2
    }
  }
  ```
- `{"type": "active_game", "data": {"game_id": "..."}}` - Active game response
- `{"type": "new_game", "game_id": "game_123"}` - New game started
- `{"type": "lobby_update", "lobby_players": [...]}` - Lobby update (players searching)
- `{"type": "game_state", ...}` - Game state update
  ```json
  {
    "type": "game_state",
    "game_id": "...",
    "hand": ["AS", "KH", "10D"],
    "round": 1,
    "current_player": "player_id",
    "attacker_id": "player_id",
    "defender_id": "player_id",
    "phase": "attack",
    "trump_suit": "S",
    "deck_size": 20,
    "table_cards": {"AS": "KS"},
    "pending_attacks": ["KH"],
    "scores": {"player1": 0, "player2": 0},
    "players": [...],
    "finished": false,
    "winner": null
  }
  ```
- `{"type": "error", "message": "..."}` - Error message

## Project Structure

```
.
├── cmd/
│   └── server/              # Main server application
├── internal/
│   ├── auth/                # Authentication & user management
│   │   ├── batch.go         # Batched database updates
│   │   ├── cache.go         # User lookup caching (TTL)
│   │   ├── handlers.go      # Auth HTTP handlers
│   │   ├── jwt.go           # JWT token management
│   │   └── user.go          # User CRUD operations
│   ├── db/                  # Database operations
│   │   ├── context.go       # Context-aware DB operations with timeouts
│   │   ├── db.go            # Core database functions
│   │   └── serialization.go # Optimized JSON serialization
│   ├── game/                # Game logic
│   │   ├── game.go          # Game mechanics
│   │   └── phase.go         # Game phase type safety
│   ├── lobby/               # Lobby/matchmaking management
│   ├── util/                # Utilities
│   │   ├── config.go        # Configuration management
│   │   ├── json_pool.go     # Pooled JSON marshaling
│   │   ├── logger.go        # Structured logging
│   │   ├── middleware.go    # HTTP middleware (CORS, Request ID, etc.)
│   │   ├── ratelimit.go     # Rate limiting
│   │   └── validation.go    # Input validation
│   └── ws/                  # WebSocket handlers
│       ├── durak_handler.go      # Durak game logic handlers
│       ├── end_turn_handler.go   # End turn handler
│       ├── game_action_handler.go # Game action handlers
│       ├── game_state_handler.go  # Game state requests
│       ├── game_state_msg.go      # Optimized message structures
│       ├── helper.go              # Connection & health utilities
│       ├── lobby_handler.go       # Lobby operations
│       ├── user_handler.go        # User info handlers
│       └── ws.go                  # Main WebSocket handler
├── migrations/              # Database migrations
├── web/                     # Web client (HTML/CSS/JS)
└── cardsClient/             # Swift iOS client (legacy)
```

## Development

### Running Migrations

**Using Makefile (Recommended):**
```bash
make migrate          # Run all migrations
make migrate-status   # Check migration status
```

**Manual:**
```bash
# Run all migrations in order
psql -U postgres -d cardgame -f migrations/init.sql
psql -U postgres -d cardgame -f migrations/add_game_players.sql
psql -U postgres -d cardgame -f migrations/add_users.sql
psql -U postgres -d cardgame -f migrations/add_user_stats.sql
psql -U postgres -d cardgame -f migrations/add_durak_support.sql
psql -U postgres -d cardgame -f migrations/add_deck.sql
psql -U postgres -d cardgame -f migrations/add_pending_attacks.sql
psql -U postgres -d cardgame -f migrations/add_discarded_cards.sql
psql -U postgres -d cardgame -f migrations/remove_max_rounds.sql
psql -U postgres -d cardgame -f migrations/add_performance_indexes.sql
```

### Building

**Using Makefile:**
```bash
make build    # Build server binary
make run      # Run server
make dev      # Run with auto-reload (requires air)
```

**Manual:**
```bash
go build -o server ./cmd/server
./server
```

### Testing

```bash
make test     # Run all tests
go test ./... # Manual test run
```

### Database Management

```bash
make clean-db  # ⚠️ WARNING: Drops all tables (deletes all data!)
make setup     # Setup database and run migrations
```

## Performance Optimizations

The project includes several performance optimizations:

- **User Lookup Caching** - In-memory cache with 5-minute TTL for frequently accessed user data
- **Batched Database Updates** - Single query updates for multiple user statistics
- **Optimized JSON Serialization** - Pooled buffers and optimized string slice marshaling
- **Structured Message Types** - Type-safe structs instead of maps for faster encoding
- **Database Indexes** - Partial and composite indexes on frequently queried columns
- **Connection Pooling** - Efficient database connection management

## Security Features

- **CORS Protection** - Configurable allowed origins
- **JWT Authentication** - Secure token-based authentication
- **Rate Limiting** - Protection against brute force attacks (5 req/min for auth endpoints)
- **Input Validation** - Card format, username, password, game ID validation
- **Query Timeouts** - Prevents hanging database queries
- **Request Body Size Limits** - Protection against DoS attacks
- **Request ID Tracing** - Unique request IDs for debugging and auditing

## API Endpoints

### Health Check

- `GET /health` - Health check endpoint
  - Returns: `200 OK` with "ok" if healthy, `503` if database unavailable

### Authentication (REST - Public)

## Configuration

### Environment Variables

**Required (Production):**
- `JWT_SECRET` - Secret key for JWT token signing (minimum 32 characters, **required in production!**)

**Optional:**
- `DATABASE_URL` - PostgreSQL connection string (default: `postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable`)
- `HTTP_ADDR` - Server address (default: `0.0.0.0:8080`)
- `ALLOWED_ORIGINS` - Comma-separated list of allowed CORS origins (default: `http://localhost:8080,http://127.0.0.1:8080`)
- `ENV` or `ENVIRONMENT` - Set to `production` to enforce security requirements
- `DB_QUERY_TIMEOUT` - Database query timeout in seconds (default: `10`)
- `MAX_REQUEST_BODY_SIZE` - Maximum request body size in bytes (default: `1048576` = 1MB)
- `WS_RECONNECT_GRACE_PERIOD` - Time allowed for reconnection before removing from lobby in seconds (default: `5`)
- `WS_WRITE_WAIT` - Time allowed to write a message to peer in seconds (default: `10`)
- `WS_PONG_WAIT` - Time allowed to read next pong message in seconds (default: `60`)
- `WS_MAX_MESSAGE_SIZE` - Maximum WebSocket message size in bytes (default: `512`)
- `TURN_TIMEOUT_DURATION` - Maximum time a player has for their turn in seconds (default: `30`)

**Example `.env` file:**
```bash
DATABASE_URL=postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable
HTTP_ADDR=0.0.0.0:8080
JWT_SECRET=your-very-long-and-secure-secret-key-at-least-32-characters-long
ALLOWED_ORIGINS=http://localhost:8080,https://yourdomain.com
ENV=production
DB_QUERY_TIMEOUT=10
MAX_REQUEST_BODY_SIZE=1048576
WS_RECONNECT_GRACE_PERIOD=5
WS_WRITE_WAIT=10
WS_PONG_WAIT=60
WS_MAX_MESSAGE_SIZE=512
TURN_TIMEOUT_DURATION=30
```

## Game Rules (Durak)

- **Objective**: Be the last player with cards (avoid being the "durak" - fool)
- **Initial Deal**: Each player starts with 5 cards
- **Trump Suit**: One suit is randomly selected as trump (beats all other suits)
- **Attack Phase**: Attacker selects cards of the same suit or value to attack
- **Defend Phase**: Defender must beat attacking cards with higher cards of the same suit or any trump
- **Pickup**: Defender can pick up all cards from the board instead of defending
- **Card Dealing**: After each turn, players draw from deck until they have at least 6 cards (if deck has cards)
- **Game End**: Last player with cards loses (becomes the "durak")

## Additional Documentation

- [IMPROVEMENTS.md](docs/IMPROVEMENTS.md) - Recommended improvements and roadmap
- [SECURITY_FIXES.md](docs/SECURITY_FIXES.md) - Security features and implementation details
- [STRUCTURED_LOGGING.md](docs/STRUCTURED_LOGGING.md) - Logging implementation guide

## License

MIT

