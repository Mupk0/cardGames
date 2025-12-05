# Card Game Backend (Go + PostgreSQL)

A multiplayer card game backend built with Go, featuring WebSocket support for real-time gameplay.

## Features

- 🎮 Real-time multiplayer card game
- 🔌 WebSocket support for live updates
- 📊 PostgreSQL database for game state persistence
- 🎯 Lobby system with ready status
- 🃏 Card game mechanics (scoring, turn management)
- 🌐 REST API for game management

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
- `{"type": "active_game", "data": {"game_id": "..."}}` - Active game response
- `{"type": "new_game", "game_id": "game_123"}` - New game started
- `{"type": "lobby_update", "lobby_players": [...]}` - Lobby update (players searching)
- `{"type": "game_state", ...}` - Game state update (hand, scores, round, trump suit, phase, etc.)
- `{"type": "error", "message": "..."}` - Error message

## Project Structure

```
.
├── cmd/
│   └── server/          # Main server application
├── internal/
│   ├── db/              # Database operations
│   ├── game/            # Game logic
│   ├── lobby/           # Lobby management
│   ├── util/            # Utilities (config)
│   └── ws/              # WebSocket handlers
├── migrations/          # Database migrations
├── web/                 # Web client (HTML)
└── cardsClient/         # Swift iOS client
```

## Development

### Running Migrations

```bash
# Initial schema
psql -U postgres -d cardgame -f migrations/init.sql

# Add users table for authentication
psql -U postgres -d cardgame -f migrations/add_users.sql
```

### Building

```bash
go build -o server ./cmd/server
```

### Testing

```bash
go test ./...
```

## Configuration

Environment variables:
- `DATABASE_URL` - PostgreSQL connection string
- `HTTP_ADDR` - Server address (default: `0.0.0.0:8080`)
- `JWT_SECRET` - Secret key for JWT token signing (default: development key, **change in production!**)

## License

MIT

