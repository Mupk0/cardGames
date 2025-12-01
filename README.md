# Card Game Backend (Go + PostgreSQL)

A multiplayer card game backend built with Go, featuring WebSocket support for real-time gameplay.

## Features

- 🎮 Real-time multiplayer card game
- 🔌 WebSocket support for live updates
- 📊 PostgreSQL database for game state persistence
- 🎯 Lobby system with ready status
- 🃏 Card game mechanics (rounds, scoring, turn management)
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

### REST API

- `GET /new_game?player_id=YOUR_ID` - Create a new game
- `GET /lobby` - Get list of players in lobby

### WebSocket

- `ws://localhost:8080/ws?player_id=YOUR_ID` - Connect to game server

**WebSocket Messages:**

**Client → Server:**
- `{"type": "set_ready", "ready": true, "rounds": 50}` - Set ready status in lobby
- `{"type": "play_card", "card": "AS"}` - Play a card
- `{"type": "get_game_state", "game_id": "game_123"}` - Request game state

**Server → Client:**
- `{"type": "new_game", "game_id": "game_123"}` - New game started
- `{"type": "lobby_update", "lobby_players": [...]}` - Lobby update
- `{"type": "game_state", ...}` - Game state update (hand, scores, round, etc.)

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
psql -U postgres -d cardgame -f migrations/init.sql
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

## License

MIT

