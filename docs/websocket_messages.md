# WebSocket message formats

Connect to **`GET /ws`** with JWT: query `?token=<JWT>` or header `Authorization: Bearer <JWT>`.

- Framing: **text** JSON, UTF-8. Max incoming message size: server config (`WS_MAX_MESSAGE_SIZE`, default 512 bytes).
- Every **client → server** message is a JSON **object** with a required string field **`type`**.

## Client → server

Only the fields listed for each `type` are allowed; extra keys are rejected.

| `type` | Allowed JSON keys | Notes |
|--------|-------------------|--------|
| `set_ready` | `type`, `ready` | `ready`: boolean or `"true"` / `"false"` |
| `play_card` | `type`, `card`, optional `card_index`, `defending_card`, `attack_card` | `card`: rank+suit e.g. `AS`, `10H`. `attack_card` when defending. |
| `end_turn` | `type` only | |
| `get_game_state` | `type`, optional `game_id` | Non-empty `game_id` must match server game id format. |
| `give_up` | `type` only | |
| `pickup` | `type` only | |
| `leave_lobby` | `type` only | |
| `get_user_info` | `type` only | |
| `get_active_game` | `type` only | |

### Card format

Rank: `2`–`9`, `10`, `J`, `Q`, `K`, `A` + suit `S`,`H`,`D`,`C` (no space). Examples: `AS`, `10H`, `KD`.

## Server → client (examples)

| `type` | Purpose |
|--------|---------|
| `game_state` | Full per-player state (hand visible only to recipient). |
| `lobby_update` | `lobby_players` list. |
| `new_game` | `game_id` assigned. |
| `error` | `message` string. |
| `user_info` | Profile payload in `data`. |
| `active_game` | `data.game_id` for current unfinished game or `""`. |

Ping/pong: server sends WebSocket **Ping** frames; clients should respond with **Pong** (default in browsers).
